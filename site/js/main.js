(() => {
  "use strict";

  const root = document.documentElement;
  const THEME_KEY = "codex-site-theme";

  // ── Theme ──────────────────────────────────────────
  function systemTheme() {
    return window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }

  function applyTheme(theme) {
    const t = theme === "light" ? "light" : "dark";
    root.setAttribute("data-theme", t);
    document.querySelector('meta[name="theme-color"]')?.setAttribute(
      "content",
      t === "dark" ? "#0a0a0b" : "#f6f5f2"
    );
  }

  function initTheme() {
    const saved = localStorage.getItem(THEME_KEY);
    applyTheme(saved || systemTheme());
    document.getElementById("theme-toggle")?.addEventListener("click", () => {
      const next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
      localStorage.setItem(THEME_KEY, next);
      applyTheme(next);
    });
    window.matchMedia("(prefers-color-scheme: light)").addEventListener("change", (e) => {
      if (!localStorage.getItem(THEME_KEY)) applyTheme(e.matches ? "light" : "dark");
    });
  }

  // ── Nav ────────────────────────────────────────────
  function initNav() {
    const nav = document.getElementById("nav");
    const burger = document.getElementById("nav-burger");
    const drawer = document.getElementById("nav-drawer");

    const onScroll = () => {
      nav?.classList.toggle("scrolled", window.scrollY > 8);
      const top = document.getElementById("to-top");
      if (top) top.hidden = window.scrollY < 480;
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    onScroll();

    burger?.addEventListener("click", () => {
      const open = drawer?.hasAttribute("hidden");
      if (open) {
        drawer.removeAttribute("hidden");
        burger.setAttribute("aria-expanded", "true");
      } else {
        drawer?.setAttribute("hidden", "");
        burger.setAttribute("aria-expanded", "false");
      }
    });

    drawer?.querySelectorAll("a").forEach((a) => {
      a.addEventListener("click", () => {
        drawer.setAttribute("hidden", "");
        burger?.setAttribute("aria-expanded", "false");
      });
    });

    document.getElementById("to-top")?.addEventListener("click", () => {
      window.scrollTo({ top: 0, behavior: "smooth" });
    });
  }

  // ── Reveal ─────────────────────────────────────────
  function initReveal() {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      document.querySelectorAll(".reveal").forEach((el) => el.classList.add("in"));
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => {
          if (e.isIntersecting) {
            e.target.classList.add("in");
            io.unobserve(e.target);
          }
        });
      },
      { rootMargin: "0px 0px -8% 0px", threshold: 0.08 }
    );
    document.querySelectorAll(".reveal").forEach((el) => io.observe(el));
  }

  // ── Pet sprite animation (official 8×11 grid) ──────
  // Cell 192×208 on 1536×2288 sheet → 8 cols × 11 rows
  // Idle: row 0, frames 0-3
  function initPets() {
    const frames = [
      { c: 0, r: 0 },
      { c: 1, r: 0 },
      { c: 2, r: 0 },
      { c: 3, r: 0 },
      { c: 2, r: 0 },
      { c: 1, r: 0 },
    ];
    let i = 0;
    const sprites = document.querySelectorAll(".pet-sprite");
    if (!sprites.length) return;

    const tick = () => {
      const f = frames[i % frames.length];
      const x = (f.c / 7) * 100;
      const y = (f.r / 10) * 100;
      sprites.forEach((el) => {
        el.style.backgroundPosition = `${x}% ${y}%`;
      });
      i += 1;
    };
    tick();
    setInterval(tick, 180);
  }

  // ── Hero video fallback ────────────────────────────
  function initHeroVideo() {
    document.querySelectorAll(".hero-video").forEach((v) => {
      v.addEventListener("error", () => {
        const fb = document.querySelector(".hero-fallback");
        if (fb) fb.style.opacity = "1";
      });
      // ensure play after theme switch / visibility
      const tryPlay = () => v.play?.().catch(() => {});
      tryPlay();
      document.addEventListener("visibilitychange", () => {
        if (!document.hidden) tryPlay();
      });
    });
  }

  // ── Smooth anchor focus ────────────────────────────
  function initAnchors() {
    document.querySelectorAll('a[href^="#"]').forEach((a) => {
      a.addEventListener("click", (e) => {
        const id = a.getAttribute("href")?.slice(1);
        if (!id) return;
        const el = document.getElementById(id);
        if (!el) return;
        e.preventDefault();
        el.scrollIntoView({ behavior: "smooth", block: "start" });
        history.replaceState(null, "", `#${id}`);
      });
    });
  }

  // ── Feature marquee: pixel rAF loop (seamless) ──────
  function initMarquee() {
    const track = document.getElementById("feature-marquee");
    if (!track) return;
    const group = track.querySelector(".marquee-group");
    if (!group) return;

    track.querySelectorAll(".marquee-group[data-clone]").forEach((n) => n.remove());
    // one clone = 2 identical strips; reset when offset reaches first width
    const clone = group.cloneNode(true);
    clone.setAttribute("data-clone", "1");
    clone.setAttribute("aria-hidden", "true");
    track.appendChild(clone);

    let x = 0;
    let last = performance.now();
    // px per second — ~ one card every ~1.2s at 300px
    const speed = 48;
    let paused = false;
    let shift = 0;

    function measure() {
      // group width includes its padding-right gap → seamless join
      shift = group.getBoundingClientRect().width;
      if (shift < 1) shift = group.scrollWidth || 1;
    }
    measure();

    const marquee = track.closest(".marquee");
    marquee?.addEventListener("mouseenter", () => { paused = true; });
    marquee?.addEventListener("mouseleave", () => { paused = false; last = performance.now(); });

    function tick(now) {
      const dt = Math.min(0.05, (now - last) / 1000);
      last = now;
      if (!paused && shift > 0) {
        x -= speed * dt;
        if (x <= -shift) x += shift;
        track.style.transform = `translate3d(${x}px, 0, 0)`;
      }
      requestAnimationFrame(tick);
    }
    requestAnimationFrame(tick);

    window.addEventListener("resize", () => {
      measure();
      // keep offset in valid range after resize
      if (shift > 0) {
        x = x % -shift;
        if (x > 0) x -= shift;
      }
    });

    // fonts / images may change width after load
    if (document.fonts?.ready) {
      document.fonts.ready.then(measure);
    }
    setTimeout(measure, 300);
  }

  initTheme();
  initNav();
  initReveal();
  initPets();
  initHeroVideo();
  initAnchors();
  initMarquee();
})();
