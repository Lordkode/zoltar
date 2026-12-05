package noyau

import (
	"net/http/httptest"
	"testing"
)

var _ Sessions = ClosedSessions{}

func TestClosedSessionsRefusesEverything(t *testing.T) {
	for _, method := range []string{"GET", "POST", "DELETE"} {
		r := httptest.NewRequestWithContext(t.Context(), method, "/api/x", nil)
		r.Header.Set("X-Zoltar-Request", "1")
		r.Header.Set("Cookie", "session=nimporte")
		ok, err := ClosedSessions{}.Authenticate(r)
		if ok || err != nil {
			t.Errorf("%s : %v %v, refus sans erreur attendu", method, ok, err)
		}
	}
}
