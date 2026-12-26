<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, type AdminUser } from '#lib/api.js';
	import { auth } from '#lib/auth.svelte.js';

	let users = $state<AdminUser[]>([]);
	let maxUsers = $state(15); // default; server sends actual on load
	let loadingUsers = $state(true);
	let error = $state<string | null>(null);
	let feedback = $state<string | null>(null);
	let newUsername = $state('');
	let newPassword = $state('');
	let creating = $state(false);

	async function loadUsers(): Promise<void> {
		loadingUsers = true;
		error = null;
		feedback = null;
		try {
			const res = await api.adminListUsers();
			users = res.users;
			maxUsers = res.max_users;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Failed to load users';
		} finally {
			loadingUsers = false;
		}
	}

	async function createUser(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		if (creating) return;
		error = null;
		const uname = newUsername.trim();
		if (!uname || newPassword.length < 8) {
			error = 'Username required; password must be at least 8 characters';
			return;
		}
		creating = true;
		try {
			const u = await api.adminCreateUser(uname, newPassword, 'user');
			users = [...users, u];
			newUsername = '';
			newPassword = '';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Create failed';
		} finally {
			creating = false;
		}
	}

	async function resetPassword(u: AdminUser): Promise<void> {
		const pw = prompt(`New password for ${u.username} (min 8 characters):`);
		if (!pw) return;
		error = null;
		feedback = null;
		try {
			await api.adminResetPassword(u.id, pw);
			feedback = `Password reset for ${u.username}. All sessions were invalidated.`;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Reset failed';
		}
	}

	async function deleteUser(u: AdminUser): Promise<void> {
		const msg = `Delete user "${u.username}"?\n\nThis permanently removes their playlists, favorites, play history, sessions, and resume positions.`;
		if (!confirm(msg)) return;
		error = null;
		feedback = null;
		try {
			await api.adminDeleteUser(u.id);
			users = users.filter((x) => x.id !== u.id);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Delete failed';
		}
	}

	onMount(() => {
		void loadUsers();
	});
</script>

{#if feedback}
	<p class="mb-4 rounded-lg border border-line bg-accent-subtle px-3 py-2 text-sm text-ink" role="status">
		{feedback}
	</p>
{/if}

{#if error}
	<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
		{error}
	</p>
{/if}

<section class="mb-6 rounded-2xl border border-line bg-surface p-4">
	<div class="flex items-center justify-between gap-2">
		<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">New user</p>
		<span class="font-mono text-[11px] tabular-nums text-ink-muted">{users.length} / {maxUsers}</span>
	</div>
	<p class="mt-1 text-xs text-ink-muted">
		New accounts are always read-only consumers. The admin role is reserved for the bootstrap
		admin and cannot be granted via the UI.
	</p>
	{#if users.length >= maxUsers}
		<p class="mt-2 rounded-md border border-line bg-surface-2 px-3 py-2 text-xs text-ink">
			User limit reached ({maxUsers}). Remove an account to add a new one.
		</p>
	{/if}
	<form onsubmit={createUser} class="mt-3 flex flex-col gap-2 sm:flex-row">
		<input
			type="text"
			bind:value={newUsername}
			placeholder="username"
			maxlength="64"
			required
			autocomplete="off"
			class="min-w-0 flex-1 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
		/>
		<input
			type="password"
			bind:value={newPassword}
			placeholder="password (min 8)"
			required
			autocomplete="new-password"
			class="min-w-0 flex-1 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
		/>
		<button
			type="submit"
			disabled={creating || users.length >= maxUsers}
			class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg disabled:opacity-50"
		>
			{creating ? 'Creating…' : 'Create'}
		</button>
	</form>
</section>

{#if loadingUsers}
	<p class="text-sm text-ink-muted">Loading users…</p>
{:else if users.length === 0}
	<p class="text-sm text-ink-muted">No users.</p>
{:else}
	<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
		{#each users as u (u.id)}
			{@const isSelf = auth.current?.id === u.id}
			<li class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center">
				<div class="min-w-0 flex-1">
					<p class="flex items-center gap-2 truncate font-medium text-ink">
						<span class="truncate">{u.username}</span>
						{#if u.role === 'admin'}
							<span
								class="rounded-full bg-accent-subtle px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-accent"
							>
								admin
							</span>
						{/if}
						{#if isSelf}
							<span class="font-mono text-[10px] uppercase tracking-wider text-ink-muted"
								>you</span
							>
						{/if}
					</p>
					<p class="truncate font-mono text-[11px] text-ink-muted">{u.id}</p>
				</div>
				<div class="flex shrink-0 items-center gap-2">
					<button
						type="button"
						onclick={() => resetPassword(u)}
						class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
					>
						Reset pw
					</button>
					<button
						type="button"
						disabled={isSelf || u.role === 'admin'}
						onclick={() => deleteUser(u)}
						class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink disabled:opacity-30"
					>
						Delete
					</button>
				</div>
			</li>
		{/each}
	</ul>
{/if}
