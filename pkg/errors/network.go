package errors

import (
	"fmt"
	"net/http"
)

func URLNotAllowed(url, allowed string) error {
	return fmt.Errorf("refusing to download %s: only addresses on %s are allowed here", url, allowed)
}

func RedirectNotAllowed(host string) error {
	return fmt.Errorf("refusing to follow a redirect to %s: a download follows at most three redirects, all of them on the hosts it is allowed to use", host)
}

func HTTPStatus(url string, code int) error {
	return fmt.Errorf("%s answered HTTP %d %s", url, code, http.StatusText(code))
}

func ResponseTooLarge(url string, limit int64) error {
	return fmt.Errorf("the answer from %s is larger than %s, the most Pierrot reads from it", url, size(limit))
}

func Download(url string, err error) error {
	return fmt.Errorf("could not download %s: %w", url, err)
}
