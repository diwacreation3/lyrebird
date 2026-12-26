<script lang="ts">
	import { goto } from '$app/navigation';
	import { auth } from '#lib/auth.svelte.js';
	import { ApiError } from '#lib/api.js';
	import ConnectCard from '#lib/components/ConnectCard.svelte';

	let username = $state('');
	let password = $state('');
	let submitting = $state(false);
	let error = $state<string | null>(null);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (submitting) return;
		error = null;
		submitting = true;
		try {
			await auth.login(username.trim(), password);
			await goto('/');
		} catch (err) {
			if (err instanceof ApiError) {
				error = err.status === 401 ? 'Wrong username or password' : err.message;
			} else {
				error = 'Could not reach the server';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<svelte:head>
	<title>Sign in · Lyrebird</title>
</svelte:head>

<main class="min-h-screen bg-canvas text-ink p-6">
	<div
		class="mx-auto flex min-h-screen max-w-5xl flex-col items-center justify-center gap-10 lg:flex-row lg:items-center lg:gap-12"
	>
		<!-- Sign-in form -->
		<div class="w-full max-w-sm">
			<header class="mb-8 text-center">
				<h1 class="font-display text-display text-ink">Lyrebird</h1>
				<p class="mt-2 text-ink-muted">Your shelf is waiting.</p>
			</header>

			<form onsubmit={submit} class="space-y-4" novalidate>
				<div>
					<label
						class="block font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted mb-1.5"
						for="username">Username</label
					>
					<input
						id="username"
						type="text"
						autocomplete="username"
						bind:value={username}
						required
						class="w-full rounded-lg border border-line bg-surface px-3 py-2 text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
						placeholder="admin"
					/>
				</div>

				<div>
					<label
						class="block font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted mb-1.5"
						for="password">Password</label
					>
					<input
						id="password"
						type="password"
						autocomplete="current-password"
						bind:value={password}
						required
						class="w-full rounded-lg border border-line bg-surface px-3 py-2 text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
					/>
				</div>

				{#if error}
					<p
						class="rounded-md border border-line bg-surface-2 text-ink text-sm px-3 py-2"
						role="alert"
					>
						{error}
					</p>
				{/if}

				<button
					type="submit"
					disabled={submitting || !username.trim() || !password}
					class="w-full rounded-lg bg-accent px-4 py-2.5 font-medium text-accent-fg transition-opacity disabled:opacity-50"
				>
					{submitting ? 'Signing in…' : 'Sign in'}
				</button>
			</form>
		</div>

		<!-- Mobile app connect card -->
		<div class="w-full max-w-sm">
			<ConnectCard />
		</div>
	</div>
</main>
