// SPDX-License-Identifier: AGPL-3.0-or-later
// Auth store: current user, login/logout, one-shot session check.

import { api, type UserInfo } from './api.js';

class AuthController {
	current = $state<UserInfo | null>(null);
	loading = $state(true);
	#checked = false;

	async check(): Promise<void> {
		if (this.#checked) return;
		this.#checked = true;
		this.loading = true;
		try {
			const res = await api.me();
			this.current = res.user;
		} catch {
			this.current = null;
		} finally {
			this.loading = false;
		}
	}

	async login(username: string, password: string): Promise<void> {
		const res = await api.login(username, password);
		this.current = res.user;
		this.#checked = true;
	}

	async logout(): Promise<void> {
		try {
			await api.logout();
		} catch {
			/* ignore network errors on logout */
		}
		this.current = null;
	}
}

export const auth = new AuthController();