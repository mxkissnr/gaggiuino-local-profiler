// Sends a finished shot to GLP (open interface, version 0). ESP32, Arduino
// core, ArduinoJson 7. Format and rules: README.md next to this file.
//
// Call sampleShot() while brewing and sendShot() once the brew has ended.

#include <ArduinoJson.h>
#include <HTTPClient.h>
#include <Preferences.h>

// Settings of your firmware, entered by the user. Never hard-code a token.
String glpAddress;  // for example "192.0.2.10:8099"
String glpToken;

const size_t MAX_SAMPLES = 600;  // 5 minutes at 2 samples per second
struct Sample { float timeS, pressureBar, temperatureC; };
Sample samples[MAX_SAMPLES];
size_t sampleCount = 0;

void sampleShot(float timeS, float pressureBar, float temperatureC) {
  if (sampleCount < MAX_SAMPLES) samples[sampleCount++] = {timeS, pressureBar, temperatureC};
}

// An id that never repeats: a random number stored once plus a counter that
// is stored too. Erasing the flash creates a new random number.
String nextShotId() {
  Preferences prefs;
  prefs.begin("glp", false);
  uint32_t device = prefs.getUInt("device", 0);
  if (device == 0) {
    device = esp_random() | 1;
    prefs.putUInt("device", device);
  }
  uint32_t n = prefs.getUInt("shot", 0) + 1;
  prefs.putUInt("shot", n);
  prefs.end();
  return String(device, HEX) + "-" + String(n);
}

// Returns true when the shot needs no further attempt. On false, call it again
// later with the same shotId, at most once a minute.
bool sendShot(const String& shotId, float durationS) {
  JsonDocument doc;
  doc["shotId"] = shotId;
  doc["durationS"] = durationS;
  doc["firmware"]["name"] = "my-controller";
  doc["firmware"]["version"] = "1.0.0";
  JsonObject s = doc["samples"].to<JsonObject>();
  JsonArray timeS = s["timeS"].to<JsonArray>();
  JsonArray pressureBar = s["pressureBar"].to<JsonArray>();
  JsonArray temperatureC = s["temperatureC"].to<JsonArray>();
  for (size_t i = 0; i < sampleCount; i++) {
    timeS.add(samples[i].timeS);
    pressureBar.add(samples[i].pressureBar);
    // A failed reading is null, never 0.
    if (isnan(samples[i].temperatureC)) temperatureC.add(nullptr);
    else temperatureC.add(samples[i].temperatureC);
  }
  String body;
  serializeJson(doc, body);

  HTTPClient http;
  http.setTimeout(5000);
  http.begin("http://" + glpAddress + "/api/ingest/v0/shots");
  http.addHeader("Content-Type", "application/json");
  http.addHeader("Authorization", "Bearer " + glpToken);
  int status = http.POST(body);
  if (status >= 400) Serial.printf("GLP: %d %s\n", status, http.getString().c_str());
  http.end();

  // No answer, too many requests or a server error: try again later.
  return status > 0 && status != 429 && status < 500;
}
