<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, type AdminUser } from '#lib/api.js';
	import { auth } from '#lib/auth.svelte.js';

	type Tab = 'users' | 'tracks' | 'upload' | 'duplicates';

	let tab = $state<Tab>('users');
	let users = $state<AdminUser[]>([]);
	let loadingUsers = $state(true);
	let error = $state<string | null>(null);

	// Create-user form
	let newUsername = $state('');
	let newPassword = $state('');
	let newRole = $state<'user' | 'admin'>('user');
	let creating = $state(false);

	// Guard: only admins belong here. Non-admins get bounced to library.
	$effect(() => {
		if (auth.current && auth.current.role !== 'admin') {
			void goto('/');
		}
	});

	async function loadUsers(): Promise<void> {
		loadingUsers = true;
		error = null;
		try {
			const res = await api.adminListUsers();
			users = res.users;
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
			const u = await api.adminCreateUser(uname, newPassword, newRole);
			users = [...users, u];
			newUsername = '';
			newPassword = '';
			newRole = 'user';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Create failed';
		} finally {
			creating = false;
		}
	}

	async function changeRole(u: AdminUser, role: 'user' | 'admin'): Promise<void> {
		if (u.role === role) return;
		error = null;
		try {
			const updated = await api.adminUpdateRole(u.id, role);
			users = users.map((x) => (x.id === u.id ? updated : x));
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Role change failed';
		}
	}

	async function resetPassword(u: AdminUser): Promise<void> {
		const pw = prompt(`New password for ${u.username} (min 8 characters):`);
		if (!pw) return;
		error = null;
		try {
			await api.adminResetPassword(u.id, pw);
			alert(`Password reset. All sessions for ${u.username} were invalidated.`);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Reset failed';
		}
	}

	async function deleteUser(u: AdminUser): Promise<void> {
		const msg = `Delete user "${u.username}"?\n\nThis permanently removes their playlists, favorites, play history, sessions, and resume positions.`;
		if (!confirm(msg)) return;
		error = null;
		try {
			await api.adminDeleteUser(u.id);
			users = users.filter((x) => x.id !== u.id);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Delete failed';
		}
	}

	onMount(() => {
		if (auth.current?.role === 'admin') void loadUsers();
	});
</script>

<svelte:head>
	<title>Admin · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-4xl px-4 py-10">
	<header class="mb-6">
		<h1 class="font-display text-heading text-ink">Admin</h1>
		<p class="mt-1 text-sm text-ink-muted">Library, users, and system controls.</p>
	</header>

	<!-- Tab bar -->
	<nav class="mb-6 flex flex-wrap gap-1 border-b border-line" role="tablist">
		{#each [['users', 'Users'], ['tracks', 'Tracks'], ['upload', 'Upload'], ['duplicates', 'Duplicates']] as [id, label] (id)}
			{@const active = tab === id}
			<button
				type="button"
				role="tab"
				aria-selected={active}
				class="rounded-t-md px-4 py-2 text-sm transition-colors {active
					? 'border-b-2 border-accent font-medium text-ink'
					: 'text-ink-muted hover:text-ink'}"
				onclick={() => (tab = id as Tab)}
			>
				{label}
			</button>
		{/each}
	</nav>

	{#if error}
		<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{/if}

	<!-- Users tab -->
	{#if tab === 'users'}
		<section class="mb-6 rounded-2xl border border-line bg-surface p-4">
			<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">New user</p>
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
				<select
					bind:value={newRole}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				>
					<option value="user">user</option>
					<option value="admin">admin</option>
				</select>
				<button
					type="submit"
					disabled={creating}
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
							<p class="truncate font-medium text-ink">
								{u.username}
								{#if isSelf}
									<span class="ml-2 font-mono text-[10px] uppercase tracking-wider text-ink-muted"
										>you</span
									>
								{/if}
							</p>
							<p class="truncate font-mono text-[11px] text-ink-muted">{u.id}</p>
						</div>
						<div class="flex shrink-0 items-center gap-2">
							<select
								value={u.role}
								onchange={(e) => changeRole(u, e.currentTarget.value as 'admin' | 'user')}
								class="rounded-lg border border-line bg-surface-2 px-2 py-1 text-xs text-ink focus:border-accent focus:outline-none"
							>
								<option value="user">user</option>
								<option value="admin">admin</option>
							</select>
							<button
								type="button"
								onclick={() => resetPassword(u)}
								class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
							>
								Reset pw
							</button>
							<button
								type="button"
								disabled={isSelf}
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
	{/if}

	<!-- Other tabs — implemented in 5.6b -->
	{#if tab === 'tracks' || tab === 'upload' || tab === 'duplicates'}
		<p class="text-sm text-ink-muted">This tab arrives in the next step.</p>
	{/if}
</main>
