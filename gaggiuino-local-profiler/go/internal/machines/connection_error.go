package machines

import (
	"encoding/json"
	"errors"
	"net"
	"syscall"
)

// Reasons POST /api/machines/{id}/test names for a failed connection (#2521).
// Each code stands for one piece of advice in the machine form, so errors with
// the same advice share a code.
const (
	connNoAnswer    = "no_answer"    // timeout, or no route to the address
	connDNS         = "dns"          // the host name could not be resolved
	connRefused     = "refused"      // the device refused the connection
	connBadResponse = "bad_response" // something answered, but not like a machine of this type
)

// unexpectedAnswerError marks an error of a device that answered, but not like
// the configured machine type. The error text stays the wrapped one.
type unexpectedAnswerError struct{ error }

func (e unexpectedAnswerError) Unwrap() error { return e.error }

// connectionErrorCode sorts an Adapter.GetStatus error into one of the codes
// above, or "" when none fits (a blocked host, a dropped connection). It never
// says more than the error text the caller gets anyway.
func connectionErrorCode(err error) string {
	var (
		dnsErr     *net.DNSError
		answer     unexpectedAnswerError
		httpErr    *machineHTTPError
		syntaxErr  *json.SyntaxError
		jsonType   *json.UnmarshalTypeError
		timeoutErr net.Error
	)
	switch {
	case errors.As(err, &dnsErr): // before the timeout check: a lookup can time out, too
		return connDNS
	case errors.As(err, &answer), errors.As(err, &httpErr), errors.As(err, &syntaxErr), errors.As(err, &jsonType):
		return connBadResponse
	case errors.Is(err, syscall.ECONNREFUSED):
		return connRefused
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH),
		errors.As(err, &timeoutErr) && timeoutErr.Timeout():
		return connNoAnswer
	}
	return ""
}
