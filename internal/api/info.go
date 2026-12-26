// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "net/http"

type serverInfo struct {
	Name                string   `json:"name"`
	Version             string   `json:"version"`
	SyncContractVersion int      `json:"sync_contract_version"`
	DefaultPort         int      `json:"default_port"`
	BaseURL             string   `json:"base_url"`
	Capabilities        []string `json:"capabilities"`
}

// getInfo — GET /api/v1/info (public, no auth).
//
// Discovery + capability negotiation + base_url hint. Clients use this
// after scanning a QR (or after the user types a URL) to confirm they've
// reached a Lyrebird server and to check the sync contract version before
// attempting login.
func (h *Handler) getInfo(w http.ResponseWriter, r *http.Request) {
	version := h.Version
	if version == "" {
		version = "0.1.0-dev"
	}
	writeJSON(w, http.StatusOK, serverInfo{
		Name:                "Lyrebird",
		Version:             version,
		SyncContractVersion: 1,
		DefaultPort:         3699,
		BaseURL:             h.publicBaseURL(r),
		Capabilities: []string{
			"sync/v1",
			"range-requests",
			"lyrics/lrc",
			"resume-positions",
			"bearer-auth",
			"qr-connect",
		},
	})
}
