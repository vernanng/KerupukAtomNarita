package httpserver

import (
	"net/http"
	"strconv"
)

// Only enhanced same-screen actions opt in. The account is a stale-page guard,
// never an authorization source. Call after the route's normal access checks.
func wantsFragment(r *http.Request, name string, account int64) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true" &&
		r.Header.Get("Narita-Fragment") == name && (name == "stock" || r.Header.Get("Narita-Account") == strconv.FormatInt(account, 10))
}

func fragmentTarget(w http.ResponseWriter, id string) {
	w.Header().Set("HX-Retarget", "#"+id)
	w.Header().Set("HX-Reselect", "#"+id)
	w.Header().Set("HX-Reswap", "outerHTML settle:0 show:none")
}
