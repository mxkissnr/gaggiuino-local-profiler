package analytics

import (
	"sort"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// The Statistics page's origin map (#2200, #2382): the countries the
// window's beans come from and one point per brewed bean. A shot counts for
// the library bean it resolves to (Sample.BeanID); a mixed shot or a bean
// outside the library is on no map.

// WorldMap is the map section of the report.
type WorldMap struct {
	Countries []MapCountry `json:"countries"` // most shots first
	Points    []MapPoint   `json:"points"`    // library order
}

// MapCountry is one origin country: the weighted shot count (a blend's
// shot is split by its origin shares), the mean score of the shots that
// reached it and its beans, most shots first.
type MapCountry struct {
	Code     string    `json:"code"`
	Shots    float64   `json:"shots"`
	AvgScore *int      `json:"avgScore"`
	Beans    []MapBean `json:"beans"`
}

// MapBean is one bean's weighted share of a country.
type MapBean struct {
	Name     string  `json:"name"`
	Shots    float64 `json:"shots"`
	AvgScore *int    `json:"avgScore"`
}

// MapPoint is one brewed bean: its primary (first) origin, its geocoded
// location when known, and its whole shot count in the window.
type MapPoint struct {
	BeanID int64    `json:"beanId"`
	Name   string   `json:"name"`
	Code   string   `json:"code"`
	Region string   `json:"region"`
	Lat    *float64 `json:"lat"`
	Lon    *float64 `json:"lon"`
	Shots  int      `json:"shots"`
}

type mapOrigin struct {
	code   string
	weight float64
}

// beanOrigins reads a bean's origins with their weights: the percent share
// when the percents sum to more than 0, else an equal split. A bean with
// only the legacy single origin has that one at weight 1.
func beanOrigins(bean library.Entity) []mapOrigin {
	var codes []string
	var percents []float64
	if list, ok := bean["origins"].([]any); ok {
		for _, item := range list {
			m, _ := item.(map[string]any)
			code, _ := m["code"].(string)
			if code == "" {
				continue
			}
			p, _ := m["percent"].(float64)
			codes = append(codes, code)
			percents = append(percents, p)
		}
	}
	if len(codes) == 0 {
		if code, _ := bean["origin"].(string); code != "" {
			codes, percents = []string{code}, []float64{0}
		}
	}
	total := 0.0
	for _, p := range percents {
		total += p
	}
	out := make([]mapOrigin, 0, len(codes))
	for i, code := range codes {
		w := 1 / float64(len(codes))
		if total > 0 {
			w = percents[i] / total
		}
		out = append(out, mapOrigin{code: code, weight: w})
	}
	return out
}

// mapBean is one library bean as the map reads it.
type mapBean struct {
	id      int64
	name    string
	origins []mapOrigin
	region  string
	lat     *float64
	lon     *float64
}

// mapBeanStat is a bean's weighted share of one country.
type mapBeanStat struct {
	name       string
	shots      float64
	scoreSum   int
	scoreCount int
}

// mapCountryStat is one country while the samples are counted: beans in
// first-seen order.
type mapCountryStat struct {
	code       string
	shots      float64
	scoreSum   int
	scoreCount int
	beans      []*mapBeanStat
	beanIndex  map[string]*mapBeanStat
}

// worldMapOf builds the map section from the window's page and the library
// beans. A blend's shot is split by its origin shares, so one shot of a
// 70/30 blend adds 0.7 to one country and 0.3 to the other.
func worldMapOf(page []Sample, beans []library.Entity) WorldMap {
	libBeans := make([]*mapBean, 0, len(beans))
	byID := make(map[int64]*mapBean, len(beans))
	for _, bean := range beans {
		origins := beanOrigins(bean)
		if len(origins) == 0 {
			continue
		}
		b := &mapBean{
			id:      int64Of(bean["id"]),
			origins: origins,
		}
		b.name, _ = bean["name"].(string)
		b.region, _ = bean["region"].(string)
		if loc, ok := bean["location"].(map[string]any); ok {
			lat, hasLat := loc["lat"].(float64)
			lon, hasLon := loc["lon"].(float64)
			if hasLat && hasLon {
				b.lat, b.lon = &lat, &lon
			}
		}
		libBeans = append(libBeans, b)
		byID[b.id] = b
	}

	beanShots := make(map[int64]int, len(libBeans))
	countries := make([]*mapCountryStat, 0)
	byCode := make(map[string]*mapCountryStat)
	for _, s := range page {
		if s.BeanID == nil {
			continue
		}
		bean, ok := byID[*s.BeanID]
		if !ok {
			continue
		}
		beanShots[bean.id]++
		for _, o := range bean.origins {
			c, ok := byCode[o.code]
			if !ok {
				c = &mapCountryStat{code: o.code, beanIndex: make(map[string]*mapBeanStat)}
				byCode[o.code] = c
				countries = append(countries, c)
			}
			c.shots += o.weight
			b, ok := c.beanIndex[bean.name]
			if !ok {
				b = &mapBeanStat{name: bean.name}
				c.beanIndex[bean.name] = b
				c.beans = append(c.beans, b)
			}
			b.shots += o.weight
			if s.Score != nil {
				c.scoreSum += *s.Score
				c.scoreCount++
				b.scoreSum += *s.Score
				b.scoreCount++
			}
		}
	}

	for _, c := range countries {
		c.shots = round1(c.shots)
		for _, b := range c.beans {
			b.shots = round1(b.shots)
		}
	}
	sort.SliceStable(countries, func(i, j int) bool { return countries[i].shots > countries[j].shots })

	out := WorldMap{
		Countries: make([]MapCountry, 0, len(countries)),
		Points:    make([]MapPoint, 0, len(libBeans)),
	}
	for _, c := range countries {
		sort.SliceStable(c.beans, func(i, j int) bool { return c.beans[i].shots > c.beans[j].shots })
		row := MapCountry{
			Code:  c.code,
			Shots: c.shots,
			Beans: make([]MapBean, 0, len(c.beans)),
		}
		if c.scoreCount > 0 {
			v := roundInt(float64(c.scoreSum) / float64(c.scoreCount))
			row.AvgScore = &v
		}
		for _, b := range c.beans {
			beanRow := MapBean{Name: b.name, Shots: b.shots}
			if b.scoreCount > 0 {
				v := roundInt(float64(b.scoreSum) / float64(b.scoreCount))
				beanRow.AvgScore = &v
			}
			row.Beans = append(row.Beans, beanRow)
		}
		out.Countries = append(out.Countries, row)
	}

	for _, bean := range libBeans {
		shots := beanShots[bean.id]
		if shots == 0 {
			continue
		}
		out.Points = append(out.Points, MapPoint{
			BeanID: bean.id,
			Name:   bean.name,
			Code:   bean.origins[0].code,
			Region: bean.region,
			Lat:    bean.lat,
			Lon:    bean.lon,
			Shots:  shots,
		})
	}
	return out
}
