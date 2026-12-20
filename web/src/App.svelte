<script lang="ts">
  import { onMount } from "svelte";
  import Logo from "./components/Logo.svelte";
  import CommandPalette from "./components/CommandPalette.svelte";
  import AuthView from "./views/AuthView.svelte";
  import SongsView from "./views/SongsView.svelte";
  import StudioView from "./views/StudioView.svelte";
  import HistoryView from "./views/HistoryView.svelte";
  import CoursesView from "./views/CoursesView.svelte";
  import OperatorView from "./views/OperatorView.svelte";
  import SettingsView from "./views/SettingsView.svelte";
  import { getMe, listSongs, logout } from "./lib/api";
  import { installAudioLifecycleHandlers } from "./lib/audio";
  import { isPianoCourseSlug } from "./lib/courses";
  import type { SongSummary, User } from "./lib/types";

  let ready = $state(false);
  let user = $state<User | null>(null);
  let demoMode = $state(false);
  let publicUrl = $state("https://moosiq.hamzaalsarakbi.com");
  let songs = $state<SongSummary[]>([]);
  let courseSongs = $state<SongSummary[]>([]);
  let songScope = $state("mine");
  let hash = $state(location.hash.replace(/^#\/?/, ""));
  let cmdOpen = $state(false);
  let toastText = $state("");
  let toastTimer = 0;

  let navEl: HTMLElement | null = $state(null);
  let indLeft = $state(0);
  let indWidth = $state(24);
  let indVisible = $state(false);

  const isMac = /Mac|iPhone|iPad/.test(navigator.platform);

  function showToast(msg: string) {
    toastText = msg;
    clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => { toastText = ""; }, 2600);
  }

  const route = $derived.by(() => {
    const [path, qs] = hash.split("?");
    const params = new URLSearchParams(qs || "");
    return { path: path || "", params };
  });

  const navKey = $derived.by(() => {
    if (route.path === "history") return "history";
    if (route.path === "learn") return "learn";
    if (route.path === "operator") return "operator";
    if (route.path.startsWith("play/") && (route.params.get("from") === "courses" || isPianoCourseSlug(route.path.slice(5)))) {
      return "learn";
    }
    if (route.path === "" || route.path.startsWith("play/")) return "songs";
    return "";
  });

  const isAuthRoute = $derived(
    route.path === "login" ||
      route.path.startsWith("invite/") ||
      route.path.startsWith("reset/") ||
      route.path === "cli-auth"
  );

  async function loadSongs(scope = songScope) {
    if (!user) return;
    songScope = scope;
    try {
      const list = await listSongs(scope);
      songs = list;
      if (scope !== "shared") {
        courseSongs = list;
      }
    } catch {
      // handled per-view
    }
  }

  async function refreshCourseSongs() {
    if (!user) return;
    try {
      const list = await listSongs("mine");
      courseSongs = list;
      if (songScope === "mine") {
        songs = list;
      }
    } catch {
      // handled per-view
    }
  }

  async function bootstrap() {
    try {
      const me = await getMe();
      if (me) {
        user = me.user;
        demoMode = me.demo;
        publicUrl = me.public_url || publicUrl;
        await loadSongs("mine");
      } else {
        user = null;
      }
    } catch {
      user = null;
    } finally {
      ready = true;
    }
  }

  function updateIndicator() {
    if (!navEl || !navKey) { indVisible = false; return; }
    const link = navEl.querySelector<HTMLAnchorElement>(`a[data-nav="${navKey}"]`);
    if (!link) { indVisible = false; return; }
    indVisible = true;
    indLeft = link.offsetLeft + 12;
    indWidth = Math.max(24, link.offsetWidth - 24);
  }

  $effect(() => {
    void navKey;
    void user;
    requestAnimationFrame(updateIndicator);
  });

  function onHashChange() {
    hash = location.hash.replace(/^#\/?/, "");
    const nextPath = hash.split("?")[0] || "";
    if (!user) return;
    if (nextPath === "learn") {
      void refreshCourseSongs();
    } else if (nextPath === "") {
      void loadSongs(songScope);
    }
  }

  function onGlobalKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k" && user) {
      e.preventDefault();
      cmdOpen = !cmdOpen;
    }
  }

  async function doSignOut() {
    if (demoMode) {
      showToast("Public demo stays signed in");
      return;
    }
    await logout();
    user = null;
    songs = [];
    courseSongs = [];
    location.hash = "#/login";
  }

  onMount(() => {
    const teardownAudio = installAudioLifecycleHandlers();
    void bootstrap();
    window.addEventListener("hashchange", onHashChange);
    window.addEventListener("resize", updateIndicator);
    return () => {
      teardownAudio();
      window.removeEventListener("hashchange", onHashChange);
      window.removeEventListener("resize", updateIndicator);
    };
  });
</script>

<svelte:window onkeydown={onGlobalKey} />

{#if !ready}
  <div class="auth-page"><Logo animated={true} size={52} /></div>
{:else if route.path.startsWith("invite/")}
  <AuthView
    mode="invite"
    code={route.path.slice(7)}
    onToast={showToast}
    onAuthed={async (u) => { user = u; await loadSongs("mine"); location.hash = "#/"; }}
  />
{:else if route.path.startsWith("reset/")}
  <AuthView
    mode="reset"
    code={route.path.slice(6)}
    onToast={showToast}
    onAuthed={async (u) => { user = u; await loadSongs("mine"); location.hash = "#/"; }}
  />
{:else if !user || route.path === "login"}
  <AuthView
    mode="login"
    onToast={showToast}
    onAuthed={async (u) => { user = u; await loadSongs("mine"); location.hash = "#/"; }}
  />
{:else if route.path === "cli-auth"}
  <AuthView
    mode="cli"
    code={route.params.get("code") || ""}
    onToast={showToast}
    onAuthed={(u) => { user = u; }}
  />
{:else}
  {#if demoMode}
    <div class="demo-strip">
      Public interactive demo · Passkey auth and uploads are read-only here. Try <b>Moonlight Sonata</b> on piano or <b>Bint El Shalabiya</b> on calibrated Arabic oud.
    </div>
  {/if}
  <header class="top">
    <div class="top-in">
      <a class="brand" href="#/"><Logo size={32} /><span>moosiq</span></a>
      <nav class="nav" bind:this={navEl}>
        <a href="#/" data-nav="songs" class:on={navKey === "songs"}>
          <svg class="ic" viewBox="0 0 16 16"><path d="M6 12.5V4l7-1.5V11" /><circle cx="4.2" cy="12.5" r="1.8" /><circle cx="11.2" cy="11" r="1.8" /></svg>
          Songs
        </a>
        <a href="#/history" data-nav="history" class:on={navKey === "history"}>
          <svg class="ic" viewBox="0 0 16 16"><circle cx="8" cy="8" r="5.8" /><path d="M8 4.8V8l2.5 1.5" /></svg>
          History
        </a>
        <a href="#/learn" data-nav="learn" class:on={navKey === "learn"}>
          <svg class="ic" viewBox="0 0 16 16"><path d="M2.5 3.5h4.2a2 2 0 012 2v8a1.5 1.5 0 00-1.5-1.5H2.5z" /><path d="M13.5 3.5H9.3a2 2 0 00-2 2v8a1.5 1.5 0 011.5-1.5h4.7z" /></svg>
          Courses
        </a>
        {#if user.operator}
          <a href="#/operator" data-nav="operator" class:on={navKey === "operator"}>
            <svg class="ic" viewBox="0 0 16 16"><path d="M8 1.9l4.9 1.8v3.9c0 2.9-2 5.2-4.9 6.4-2.9-1.2-4.9-3.5-4.9-6.4V3.7z" /></svg>
            Operator
          </a>
        {/if}
        <span
          class="ind"
          style={`opacity:${indVisible ? 1 : 0};width:${indWidth}px;transform:translateX(${indLeft}px)`}
        ></span>
      </nav>
      <div class="spacer"></div>
      <button type="button" class="search-slot" onclick={() => (cmdOpen = true)}>
        <svg class="ic" viewBox="0 0 16 16"><circle cx="7.2" cy="7.2" r="4.6" /><path d="M10.7 10.7L14 14" /></svg>
        <span>Search</span>
        <kbd>{isMac ? "⌘K" : "Ctrl K"}</kbd>
      </button>
      <details class="menu">
        <summary class="me">
          <span class="av" style="background:var(--rh)">{user.username[0]?.toUpperCase()}</span>
          <span>{user.username}</span>
        </summary>
        <div class="pop">
          <a href="#/settings">Passkeys &amp; MCP</a>
          {#if user.operator}
            <a href="#/operator">Operator panel</a>
          {/if}
          <button type="button" onclick={doSignOut}>Sign out</button>
        </div>
      </details>
    </div>
  </header>

  <main class="scroll-body" class:bare={route.path.startsWith("play/")}>
    {#if route.path.startsWith("play/")}
      {@const viewParam = route.params.get("view")}
      <StudioView
        slug={route.path.slice(5)}
        initialView={viewParam === "tiles" || viewParam === "sheet" || viewParam === "split" || viewParam === "neck" ? viewParam : undefined}
        fromCourses={route.params.get("from") === "courses"}
        demo={demoMode}
        onToast={showToast}
      />
    {:else if route.path === "history"}
      <HistoryView />
    {:else if route.path === "learn"}
      <CoursesView songs={courseSongs} />
    {:else if route.path === "operator" && user.operator}
      <OperatorView currentUsername={user.username} onToast={showToast} />
    {:else if route.path === "settings"}
      <SettingsView {publicUrl} demo={demoMode} onToast={showToast} />
    {:else}
      <SongsView {songs} {user} scope={songScope} onScopeChange={(s) => loadSongs(s)} />
    {/if}
  </main>

  <CommandPalette
    bind:open={cmdOpen}
    {songs}
    isOperator={user.operator}
    onNavigate={(href) => { location.hash = href; }}
  />
{/if}

{#if toastText}
  <div class="toast" role="status">{toastText}</div>
{/if}
