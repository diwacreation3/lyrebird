// SPDX-License-Identifier: GPL-2.0-or-later

package api

import "net/http"

type serverInfo struct {
	Name                string   `json:"name"`
	Version             string   `json:"version"`
	SyncContractVersion int      `json:"sync_contract_version"`
	DefaultPort         int      `json:"default_port"`
	Capabilities        []string `json:"capabilities"`
}

// serverInfo — GET /api/v1/info (public, no auth).
//
// Static-ish descriptor for client discovery + capability negotiation.
// Kotlin clients use this for QR-connect preflight: after scanning a QR
// that encodes {base_url, ...}, hit /info to confirm it's a Lyrebird
// server and check the sync contract version before attempting login.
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
		Capabilities: []string{
			"sync/v1",
			"range-requests",
			"lyrics/lrc",
			"resume-positions",
			"bearer-auth",
		},
	})
}
