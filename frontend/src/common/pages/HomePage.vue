<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      data-testid="custom-home-frame"
      :src="homeContentUrl"
      :title="t('home.customContentFrameTitle')"
      class="h-screen w-full border-0"
      allowfullscreen
      referrerpolicy="no-referrer"
      :sandbox="homeContentIframeSandbox"
    ></iframe>
    <div v-else data-testid="sanitized-home-content" v-html="sanitizedHomeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 dark:border-dark-800 sm:px-6">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-9 w-9 shrink-0 rounded-lg object-contain" />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="compactEntryTo"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img :src="siteLogo || '/logo.svg'" alt="Logo" class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain" />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <div class="mt-8 flex flex-wrap items-center justify-center gap-3">
          <router-link
            :to="compactEntryTo"
            class="inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
          >
            {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
          </router-link>
          <router-link
            v-if="modelPlazaEnabled"
            data-testid="compact-model-plaza-link"
            to="/model-plaza"
            class="inline-flex min-h-10 items-center justify-center gap-2 rounded-lg border border-gray-300 bg-white px-5 py-2.5 text-sm font-medium text-gray-700 hover:bg-gray-100 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-200 dark:hover:bg-dark-800"
          >
            <Icon name="grid" size="sm" />
            {{ t('nav.modelPlaza') }}
          </router-link>
        </div>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] dark:border-dark-800 dark:text-dark-400 sm:px-6">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page -->
  <div
    v-else
    data-testid="default-home"
    class="relative flex min-h-screen flex-col overflow-x-hidden bg-slate-50 text-slate-900 transition-colors duration-200 dark:bg-dark-950 dark:text-slate-100"
  >
    <!-- 1. Top Promo / Announcement Banner -->
    <div
      v-if="!promoBannerDismissed"
      data-testid="home-promo-banner"
      class="relative z-40 bg-gradient-to-r from-primary-600 via-teal-600 to-emerald-600 px-4 py-2.5 text-white"
    >
      <div class="mx-auto flex max-w-6xl items-center justify-center gap-2 pr-8 text-center text-xs font-medium sm:text-sm">
        <span class="inline-flex shrink-0 items-center rounded-full bg-white/20 px-2 py-0.5 text-[11px] font-semibold backdrop-blur-sm">
          {{ t('home.landing.promoBadge') }}
        </span>
        <span class="min-w-0 truncate sm:whitespace-normal">
          {{ paymentEnabled ? t('home.landing.promoText') : t('home.landing.promoTextNoPayment') }}
        </span>
        <router-link
          :to="primaryCtaTo"
          class="ml-1 hidden shrink-0 items-center font-semibold underline decoration-white/60 underline-offset-4 hover:text-primary-100 sm:inline-flex"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : (registrationEnabled ? t('home.landing.promoCtaRegister') : t('home.landing.promoCtaLogin')) }} &rarr;
        </router-link>
      </div>
      <button
        type="button"
        data-testid="close-promo-banner"
        :aria-label="t('home.landing.closeBanner')"
        class="absolute right-3 top-1/2 -translate-y-1/2 rounded-md p-1 text-white/80 transition hover:bg-white/15 hover:text-white"
        @click="promoBannerDismissed = true"
      >
        <Icon name="x" size="sm" :stroke-width="2" />
      </button>
    </div>

    <!-- 2. Sticky Glass Header -->
    <header class="sticky top-0 z-30 border-b border-slate-200/70 bg-white/80 backdrop-blur-md transition-colors dark:border-dark-800/80 dark:bg-dark-950/80">
      <nav class="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-3.5 sm:px-6">
        <router-link to="/home" class="flex min-w-0 items-center gap-2.5">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-white shadow-sm ring-1 ring-slate-200/80 dark:bg-dark-800 dark:ring-dark-700">
            <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
          </div>
          <div class="flex min-w-0 flex-col">
            <span class="truncate text-base font-bold leading-tight tracking-tight text-slate-900 dark:text-white">
              {{ siteName }}
            </span>
            <span class="hidden truncate text-[11px] font-medium text-slate-500 dark:text-slate-400 sm:block">
              {{ siteSubtitle }}
            </span>
          </div>
        </router-link>

        <!-- Desktop Nav Links -->
        <div class="hidden items-center gap-1 md:flex">
          <a
            href="#models"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            {{ t('home.landing.nav.models') }}
          </a>
          <a
            href="#quickstart"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            {{ t('home.landing.nav.quickstart') }}
          </a>
          <a
            href="#comparison"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            {{ t('home.landing.nav.comparison') }}
          </a>
          <router-link
            v-if="publicStatusEnabled"
            to="/monitor/public"
            data-testid="nav-public-status"
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            <span class="h-2 w-2 rounded-full bg-emerald-500" />
            {{ t('home.landing.nav.status') }}
          </router-link>
          <router-link
            to="/key-usage"
            data-testid="nav-key-usage"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            {{ t('home.landing.nav.keyUsage') }}
          </router-link>
        </div>

        <!-- Right Actions -->
        <div class="flex shrink-0 items-center gap-2">
          <LocaleSwitcher />

          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="hidden h-9 w-9 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-100 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-300 dark:hover:bg-dark-800 sm:flex"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="sm" />
          </a>

          <button
            type="button"
            data-testid="home-theme-toggle"
            class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-100 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-300 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>

          <router-link
            v-if="isAuthenticated"
            :to="dashboardPath"
            class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-slate-900 px-3 text-xs font-semibold text-white transition hover:bg-slate-800 dark:bg-white dark:text-slate-900 dark:hover:bg-slate-200"
          >
            <span class="flex h-5 w-5 items-center justify-center rounded-full bg-gradient-to-br from-primary-400 to-primary-600 text-[10px] font-semibold text-white">
              {{ userInitial }}
            </span>
            <span>{{ t('home.dashboard') }}</span>
          </router-link>
          <template v-else>
            <router-link
              :to="loginTo"
              class="hidden rounded-lg px-3 py-2 text-sm font-medium text-slate-700 transition hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800 sm:inline-flex"
            >
              {{ t('home.login') }}
            </router-link>
            <router-link
              v-if="registrationEnabled"
              :to="registerTo"
              class="inline-flex h-9 items-center rounded-lg bg-primary-600 px-3.5 text-sm font-semibold text-white shadow-sm shadow-primary-500/30 transition hover:bg-primary-700"
            >
              {{ t('home.landing.nav.registerFree') }}
            </router-link>
            <router-link
              v-else
              :to="loginTo"
              class="inline-flex h-9 items-center rounded-lg bg-primary-600 px-3.5 text-sm font-semibold text-white shadow-sm shadow-primary-500/30 transition hover:bg-primary-700 sm:hidden"
            >
              {{ t('home.login') }}
            </router-link>
          </template>

          <button
            type="button"
            data-testid="home-mobile-menu-btn"
            :aria-label="t('home.landing.nav.openMenu')"
            :aria-expanded="mobileMenuOpen"
            class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-100 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800 md:hidden"
            @click="mobileMenuOpen = !mobileMenuOpen"
          >
            <Icon :name="mobileMenuOpen ? 'x' : 'menu'" size="sm" />
          </button>
        </div>
      </nav>

      <!-- Mobile Dropdown Menu -->
      <div
        v-if="mobileMenuOpen"
        data-testid="home-mobile-menu"
        class="border-t border-slate-200 bg-white px-4 py-3 dark:border-dark-800 dark:bg-dark-950 md:hidden"
      >
        <div class="flex flex-col gap-1">
          <a
            href="#models"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.models') }}
          </a>
          <a
            href="#quickstart"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.quickstart') }}
          </a>
          <a
            href="#comparison"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.comparison') }}
          </a>
          <router-link
            v-if="publicStatusEnabled"
            to="/monitor/public"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.statusOnline') }}
          </router-link>
          <router-link
            to="/key-usage"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.keyUsageNoLogin') }}
          </router-link>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.viewDocs') }}
          </a>
          <router-link
            v-if="!isAuthenticated"
            :to="loginTo"
            class="rounded-lg px-3 py-2 text-sm font-medium text-primary-600 hover:bg-primary-50 dark:text-primary-400 dark:hover:bg-dark-800"
            @click="mobileMenuOpen = false"
          >
            {{ t('home.landing.nav.loginPrompt') }}
          </router-link>
        </div>
      </div>
    </header>

    <main id="top" class="relative flex-1 overflow-x-hidden">
      <!-- Ambient Background -->
      <div class="bg-grid-pattern pointer-events-none absolute inset-x-0 top-0 h-[760px]" />
      <div class="pointer-events-none absolute -right-32 -top-24 h-96 w-96 rounded-full bg-primary-400/20 blur-3xl dark:bg-primary-500/15" />
      <div class="pointer-events-none absolute -left-32 top-40 h-80 w-80 rounded-full bg-emerald-400/15 blur-3xl dark:bg-emerald-500/10" />

      <!-- 3. Hero Section -->
      <section class="relative mx-auto max-w-6xl px-4 pb-14 pt-10 sm:px-6 sm:pt-16 lg:pb-20 lg:pt-20">
        <div class="grid items-center gap-10 lg:grid-cols-12 lg:gap-12">
          <!-- Hero Left -->
          <div class="min-w-0 text-center lg:col-span-6 lg:text-left">
            <router-link
              v-if="publicStatusEnabled"
              to="/monitor/public"
              data-testid="hero-status-pill"
              class="mb-5 inline-flex max-w-full items-center gap-2 rounded-full border border-emerald-200/80 bg-emerald-50/90 px-3.5 py-1.5 text-xs font-medium text-emerald-800 shadow-sm transition hover:bg-emerald-100/80 dark:border-emerald-800/60 dark:bg-emerald-950/50 dark:text-emerald-300 dark:hover:bg-emerald-900/50"
            >
              <span class="pulse-dot relative inline-block h-2 w-2 shrink-0 rounded-full bg-emerald-500" />
              <span class="truncate">{{ t('home.landing.hero.statusNormal') }}</span>
              <span class="shrink-0 text-emerald-600 dark:text-emerald-400">{{ t('home.landing.hero.viewMonitor') }} &rarr;</span>
            </router-link>
            <div
              v-else
              class="mb-5 inline-flex max-w-full items-center gap-2 rounded-full border border-emerald-200/80 bg-emerald-50/90 px-3.5 py-1.5 text-xs font-medium text-emerald-800 shadow-sm dark:border-emerald-800/60 dark:bg-emerald-950/50 dark:text-emerald-300"
            >
              <span class="pulse-dot relative inline-block h-2 w-2 shrink-0 rounded-full bg-emerald-500" />
              <span class="truncate">{{ t('home.landing.hero.statusNormal') }}</span>
            </div>

            <h1 class="text-3xl font-extrabold tracking-tight text-slate-900 dark:text-white sm:text-5xl lg:leading-[1.15]">
              {{ t('home.landing.hero.titlePrefix') }}<span class="bg-gradient-to-r from-primary-600 to-emerald-500 bg-clip-text text-transparent dark:from-primary-400 dark:to-emerald-300">{{ t('home.landing.hero.titleHighlight') }}</span>
            </h1>

            <p class="mt-5 text-base leading-relaxed text-slate-600 dark:text-slate-300 sm:text-lg">
              {{ t('home.landing.hero.description') }}
            </p>

            <!-- Primary & Secondary CTAs -->
            <div class="mt-7 flex flex-col items-center justify-center gap-3 sm:flex-row lg:justify-start">
              <router-link
                :to="primaryCtaTo"
                data-testid="hero-primary-cta"
                class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-primary-600 to-emerald-600 px-7 py-3.5 text-base font-semibold text-white shadow-lg shadow-primary-500/30 transition hover:-translate-y-0.5 hover:from-primary-700 hover:to-emerald-700 sm:w-auto"
              >
                <span>
                  {{ isAuthenticated ? t('home.goToDashboard') : (registrationEnabled ? t('home.landing.hero.primaryCtaRegister') : t('home.landing.hero.primaryCtaLogin')) }}
                </span>
                <Icon name="arrowRight" size="sm" :stroke-width="2" />
              </router-link>

              <router-link
                v-if="modelPlazaEnabled"
                data-testid="default-model-plaza-link"
                to="/model-plaza"
                class="inline-flex w-full items-center justify-center gap-2 rounded-xl border border-slate-300 bg-white/90 px-6 py-3.5 text-base font-semibold text-slate-700 shadow-sm backdrop-blur-sm transition hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900/90 dark:text-slate-200 dark:hover:bg-dark-800 sm:w-auto"
              >
                <Icon name="grid" size="sm" class="text-primary-500" />
                <span>{{ t('nav.modelPlaza') }}</span>
              </router-link>
              <a
                v-else
                href="#models"
                class="inline-flex w-full items-center justify-center gap-2 rounded-xl border border-slate-300 bg-white/90 px-6 py-3.5 text-base font-semibold text-slate-700 shadow-sm backdrop-blur-sm transition hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900/90 dark:text-slate-200 dark:hover:bg-dark-800 sm:w-auto"
              >
                <Icon name="grid" size="sm" class="text-primary-500" />
                <span>{{ t('home.landing.hero.secondaryCtaModels') }}</span>
              </a>
            </div>

            <!-- Friction Reducers -->
            <div class="mt-5 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 text-xs text-slate-500 dark:text-slate-400 lg:justify-start">
              <span class="inline-flex items-center gap-1.5">
                <Icon name="check" size="xs" class="text-emerald-500" :stroke-width="2.2" />
                {{ paymentEnabled ? t('home.landing.hero.frictionPayment') : t('home.landing.hero.frictionPayAsYouGo') }}
              </span>
              <span class="inline-flex items-center gap-1.5">
                <Icon name="check" size="xs" class="text-emerald-500" :stroke-width="2.2" />
                {{ hasQuickOAuth ? t('home.landing.hero.frictionOAuth') : t('home.landing.hero.frictionFastSignup') }}
              </span>
              <span class="inline-flex items-center gap-1.5">
                <Icon name="check" size="xs" class="text-emerald-500" :stroke-width="2.2" />
                {{ t('home.landing.hero.frictionNeverExpire') }}
              </span>
            </div>
          </div>

          <!-- Hero Right: Interactive Code Preview -->
          <div class="flex w-full min-w-0 justify-center lg:col-span-6 lg:justify-end">
            <HomeHeroCodePreview :api-base-url="apiBaseUrl" />
          </div>
        </div>

        <!-- 4. Ecosystem Compatibility Strip -->
        <div class="mt-12 rounded-2xl border border-slate-200/80 bg-white/80 p-4 shadow-sm backdrop-blur-sm dark:border-dark-800 dark:bg-dark-900/70 sm:p-5">
          <div class="flex flex-col items-center justify-between gap-4 lg:flex-row">
            <div class="text-xs font-semibold uppercase tracking-wider text-slate-400 dark:text-slate-500">
              {{ t('home.landing.ecosystem.label') }}
            </div>
            <div class="flex flex-wrap items-center justify-center gap-2.5 sm:gap-3">
              <span
                v-for="client in ecosystemClients"
                :key="client"
                class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700 dark:border-dark-700 dark:bg-dark-800/80 dark:text-slate-200"
              >
                {{ client }}
              </span>
              <span class="rounded-lg border border-primary-200 bg-primary-50 px-3 py-1.5 text-xs font-semibold text-primary-700 dark:border-primary-800/60 dark:bg-primary-950/40 dark:text-primary-300">
                {{ t('home.landing.ecosystem.mediaStudio') }}
              </span>
            </div>
          </div>
        </div>
      </section>

      <!-- 5. Models Showcase -->
      <HomeModelsShowcase :primary-cta-to="primaryCtaTo" :model-plaza-enabled="modelPlazaEnabled" />

      <!-- 6. Core Advantages + 3-Step Quickstart -->
      <section id="quickstart" class="py-16 sm:py-20">
        <div class="mx-auto max-w-6xl px-4 sm:px-6">
          <div class="mx-auto max-w-2xl text-center">
            <span class="text-xs font-semibold uppercase tracking-wider text-primary-600 dark:text-primary-400">
              {{ t('home.landing.advantages.eyebrow') }}
            </span>
            <h2 class="mt-1 text-2xl font-bold tracking-tight text-slate-900 dark:text-white sm:text-3xl">
              {{ t('home.landing.advantages.title') }}
            </h2>
          </div>

          <div class="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            <article
              v-for="item in advantageCards"
              :key="item.id"
              class="rounded-2xl border border-slate-200/80 bg-white p-6 shadow-sm transition hover:-translate-y-0.5 hover:shadow-md dark:border-dark-800 dark:bg-dark-900/70"
            >
              <div :class="['mb-4 flex h-11 w-11 items-center justify-center rounded-xl', item.iconWrapClass]">
                <Icon :name="item.icon" size="md" />
              </div>
              <h3 class="text-base font-bold text-slate-900 dark:text-white">
                {{ item.title }}
              </h3>
              <p class="mt-2 text-sm leading-relaxed text-slate-600 dark:text-slate-400">
                {{ item.desc }}
              </p>
            </article>
          </div>

          <!-- 3-Step Quickstart -->
          <div class="mt-14 rounded-3xl border border-slate-200/80 bg-gradient-to-br from-white to-slate-50 p-6 shadow-sm dark:border-dark-800 dark:from-dark-900 dark:to-dark-950 sm:p-10">
            <div class="text-center">
              <h3 class="text-xl font-bold text-slate-900 dark:text-white sm:text-2xl">
                {{ t('home.landing.steps.title') }}
              </h3>
              <p class="mt-1.5 text-sm text-slate-600 dark:text-slate-400">
                {{ t('home.landing.steps.subtitle') }}
              </p>
            </div>
            <div class="mt-8 grid gap-6 md:grid-cols-3">
              <div
                v-for="step in quickStartSteps"
                :key="step.num"
                class="rounded-2xl border border-slate-200/70 bg-white p-5 dark:border-dark-800 dark:bg-dark-900/80"
              >
                <div class="mb-3 inline-flex h-8 w-8 items-center justify-center rounded-lg bg-primary-600 text-xs font-bold text-white">
                  {{ step.num }}
                </div>
                <h4 class="text-base font-bold text-slate-900 dark:text-white">
                  {{ step.title }}
                </h4>
                <p class="mt-1.5 text-sm text-slate-600 dark:text-slate-400">
                  {{ step.desc }}
                </p>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 7. Comparison Table -->
      <section
        id="comparison"
        class="border-t border-slate-200/70 bg-white py-16 dark:border-dark-800 dark:bg-dark-900/40 sm:py-20"
      >
        <div class="mx-auto max-w-4xl px-4 sm:px-6">
          <div class="text-center">
            <span class="text-xs font-semibold uppercase tracking-wider text-primary-600 dark:text-primary-400">
              {{ t('home.landing.comparison.eyebrow') }}
            </span>
            <h2 class="mt-1 text-2xl font-bold tracking-tight text-slate-900 dark:text-white sm:text-3xl">
              {{ t('home.landing.comparison.title') }}
            </h2>
            <p class="mt-2 text-sm text-slate-600 dark:text-slate-400">
              {{ t('home.landing.comparison.subtitle') }}
            </p>
          </div>

          <div class="mt-8 overflow-hidden rounded-2xl border border-slate-200 shadow-sm dark:border-dark-800">
            <div class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead>
                  <tr class="border-b border-slate-200 bg-slate-50 dark:border-dark-800 dark:bg-dark-900">
                    <th class="px-5 py-4 font-semibold text-slate-700 dark:text-slate-300">
                      {{ t('home.landing.comparison.headers.dimension') }}
                    </th>
                    <th class="px-5 py-4 font-semibold text-slate-500 dark:text-slate-400">
                      {{ t('home.landing.comparison.headers.official') }}
                    </th>
                    <th class="bg-primary-50/70 px-5 py-4 font-bold text-primary-700 dark:bg-primary-950/40 dark:text-primary-300">
                      {{ t('home.landing.comparison.headers.platform') }}
                    </th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-200 bg-white dark:divide-dark-800 dark:bg-dark-950/60">
                  <tr v-for="row in comparisonRows" :key="row.id">
                    <td class="px-5 py-4 font-medium text-slate-900 dark:text-white">
                      {{ row.dimension }}
                    </td>
                    <td class="px-5 py-4 text-slate-500 dark:text-slate-400">
                      {{ row.official }}
                    </td>
                    <td class="bg-primary-50/30 px-5 py-4 font-medium text-slate-900 dark:bg-primary-950/20 dark:text-white">
                      <span class="mr-1.5 text-emerald-500" aria-hidden="true">&#10003;</span>{{ row.platform }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </section>

      <!-- 8. Closing CTA -->
      <section class="py-16 sm:py-20">
        <div class="mx-auto max-w-5xl px-4 sm:px-6">
          <div class="relative overflow-hidden rounded-3xl bg-gradient-to-br from-slate-900 via-slate-900 to-primary-900 px-6 py-12 text-center text-white shadow-xl sm:px-12 sm:py-16">
            <div class="pointer-events-none absolute -right-16 -top-16 h-64 w-64 rounded-full bg-primary-500/20 blur-3xl" />
            <div class="pointer-events-none absolute -bottom-16 -left-16 h-64 w-64 rounded-full bg-emerald-500/20 blur-3xl" />
            <div class="relative z-10">
              <h2 class="text-2xl font-extrabold tracking-tight sm:text-4xl">
                {{ t('home.landing.closing.title') }}
              </h2>
              <p class="mx-auto mt-3 max-w-xl text-sm text-slate-300 sm:text-base">
                {{ t('home.landing.closing.description') }}
              </p>
              <div class="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
                <router-link
                  :to="primaryCtaTo"
                  class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-primary-500 px-8 py-3.5 text-base font-semibold text-white shadow-lg shadow-primary-500/30 transition hover:bg-primary-400 sm:w-auto"
                >
                  {{ isAuthenticated ? t('home.goToDashboard') : (registrationEnabled ? t('home.landing.closing.primaryRegister') : t('home.landing.closing.primaryLogin')) }} &rarr;
                </router-link>
                <router-link
                  v-if="!isAuthenticated && registrationEnabled"
                  data-testid="closing-login-cta"
                  :to="loginTo"
                  class="inline-flex w-full items-center justify-center rounded-xl border border-white/20 bg-white/10 px-6 py-3.5 text-base font-medium text-white backdrop-blur-sm transition hover:bg-white/20 sm:w-auto"
                >
                  {{ t('home.landing.closing.secondaryLogin') }}
                </router-link>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>

    <!-- 9. Commercial Footer -->
    <footer class="border-t border-slate-200 bg-white py-10 dark:border-dark-800 dark:bg-dark-950">
      <div class="mx-auto max-w-6xl px-4 sm:px-6">
        <div class="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
          <div class="lg:col-span-2">
            <div class="flex items-center gap-2.5">
              <div class="flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-white shadow-sm ring-1 ring-slate-200 dark:bg-dark-800 dark:ring-dark-700">
                <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
              </div>
              <span class="text-base font-bold text-slate-900 dark:text-white">{{ siteName }}</span>
            </div>
            <p class="mt-3 max-w-sm text-xs leading-relaxed text-slate-500 dark:text-slate-400">
              {{ t('home.landing.footer.description') }}
            </p>
            <p v-if="contactInfo" class="mt-2 text-xs text-slate-500 dark:text-slate-400">
              {{ t('home.landing.footer.contact') }}: {{ contactInfo }}
            </p>
          </div>

          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-slate-900 dark:text-white">
              {{ t('home.landing.footer.quickLinks') }}
            </h4>
            <ul class="mt-3 space-y-2 text-sm text-slate-500 dark:text-slate-400">
              <li>
                <router-link
                  v-if="modelPlazaEnabled"
                  to="/model-plaza"
                  class="hover:text-primary-600 dark:hover:text-primary-400"
                >
                  {{ t('home.landing.footer.modelsPricing') }}
                </router-link>
                <a
                  v-else
                  href="#models"
                  class="hover:text-primary-600 dark:hover:text-primary-400"
                >
                  {{ t('home.landing.footer.modelsPricing') }}
                </a>
              </li>
              <li v-if="publicStatusEnabled">
                <router-link to="/monitor/public" class="hover:text-primary-600 dark:hover:text-primary-400">
                  {{ t('home.landing.footer.publicStatus') }}
                </router-link>
              </li>
              <li>
                <router-link to="/key-usage" class="hover:text-primary-600 dark:hover:text-primary-400">
                  {{ t('home.landing.footer.keyUsage') }}
                </router-link>
              </li>
            </ul>
          </div>

          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-slate-900 dark:text-white">
              {{ t('home.landing.footer.supportLegal') }}
            </h4>
            <ul class="mt-3 space-y-2 text-sm text-slate-500 dark:text-slate-400">
              <li v-if="supportChatEnabled">
                <router-link to="/support" class="hover:text-primary-600 dark:hover:text-primary-400">
                  {{ t('home.landing.footer.supportCenter') }}
                </router-link>
              </li>
              <li v-if="docUrl">
                <a
                  :href="docUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="hover:text-primary-600 dark:hover:text-primary-400"
                >
                  {{ t('home.landing.footer.docs') }}
                </a>
              </li>
              <li v-for="doc in legalDocuments" :key="doc.id">
                <router-link :to="`/legal/${doc.id}`" class="hover:text-primary-600 dark:hover:text-primary-400">
                  {{ doc.title }}
                </router-link>
              </li>
            </ul>
          </div>
        </div>

        <div class="mt-8 flex flex-col items-center justify-between gap-2 border-t border-slate-200 pt-6 text-xs text-slate-400 dark:border-dark-800 sm:flex-row">
          <p>&copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</p>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, inject, watch } from 'vue'
import { routeLocationKey } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/features/auth'
import { useAppStore } from '@/core/stores/appStore'
import { adminLandingPath } from '@/core/routes/adminPermissions'
import LocaleSwitcher from '@/common/widgets/data/LocaleSwitcher.vue'
import HomeHeroCodePreview from '@/common/widgets/home/HomeHeroCodePreview.vue'
import HomeModelsShowcase from '@/common/widgets/home/HomeModelsShowcase.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { IconName } from '@/common/widgets/icons/iconPaths'
import { FeatureFlags, isFeatureFlagEnabled } from '@/core/services/featureFlags'
import { sanitizeUrl } from '@/core/utils/url'
import {
  resolveHomeContentIframeSandbox,
  resolveHomeContentUrl,
  sanitizeHomeContentHtml,
} from '@/core/utils/homeContent'
import { safeLocalStorage } from '@/core/utils/safeStorage'
import {
  buildPreservedRouteLocation,
  captureAffiliateReferralFromQuery,
  readQueryRecord,
} from '@/core/utils/referralQuery'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()
const injectedRoute = inject(routeLocationKey, null)

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const homeContentUrl = computed(() => resolveHomeContentUrl(homeContent.value))
const sanitizedHomeContent = computed(() => sanitizeHomeContentHtml(homeContent.value))
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const registrationEnabled = computed(() => appStore.cachedPublicSettings?.registration_enabled === true)
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const supportChatEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.supportChat))
const publicStatusEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.channelMonitorShare))
const apiBaseUrl = computed(() => appStore.cachedPublicSettings?.api_base_url || '')
const contactInfo = computed(() => appStore.cachedPublicSettings?.contact_info?.trim() || '')
const legalDocuments = computed(() => appStore.cachedPublicSettings?.login_agreement_documents ?? [])
const hasQuickOAuth = computed(() =>
  Boolean(
    appStore.cachedPublicSettings?.linuxdo_oauth_enabled ||
      appStore.cachedPublicSettings?.wechat_oauth_enabled ||
      appStore.cachedPublicSettings?.github_oauth_enabled ||
      appStore.cachedPublicSettings?.google_oauth_enabled ||
      appStore.cachedPublicSettings?.oidc_oauth_enabled ||
      appStore.cachedPublicSettings?.dingtalk_oauth_enabled,
  ),
)

const isHomeContentUrl = computed(() => homeContentUrl.value !== '')
const homeContentIframeSandbox = computed(() =>
  resolveHomeContentIframeSandbox(homeContentUrl.value),
)

// Theme & interactive UI state
const isDark = ref(document.documentElement.classList.contains('dark'))
const promoBannerDismissed = ref(false)
const mobileMenuOpen = ref(false)

// Auth state & referral query preservation
const currentQuery = computed(() => readQueryRecord(injectedRoute?.query))
const currentPath = computed(
  () => injectedRoute?.path || (typeof window !== 'undefined' ? window.location.pathname : '/home'),
)
const loginTo = computed(() =>
  buildPreservedRouteLocation('/login', currentQuery.value, currentPath.value),
)
const registerTo = computed(() =>
  buildPreservedRouteLocation('/register', currentQuery.value, currentPath.value),
)
const isAuthenticated = computed(() => authStore.isAuthenticated)
const dashboardPath = computed(() =>
  adminLandingPath(authStore, appStore.cachedPublicSettings?.support_chat_enabled === true),
)
const compactEntryTo = computed(() => (isAuthenticated.value ? dashboardPath.value : loginTo.value))
const primaryCtaTo = computed(() => {
  if (isAuthenticated.value) return dashboardPath.value
  return registrationEnabled.value ? registerTo.value : loginTo.value
})

const ecosystemClients = [
  'Claude Code',
  'Codex CLI',
  'Cursor',
  'Cline / Roo Code',
  'Cherry Studio',
]

const advantageCards = computed<Array<{
  id: string
  icon: IconName
  iconWrapClass: string
  title: string
  desc: string
}>>(() => [
  {
    id: 'coding',
    icon: 'terminal',
    iconWrapClass: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
    title: t('home.landing.advantages.items.coding.title'),
    desc: t('home.landing.advantages.items.coding.desc'),
  },
  {
    id: 'multimodal',
    icon: 'camera',
    iconWrapClass: 'bg-primary-500/10 text-primary-600 dark:text-primary-400',
    title: t('home.landing.advantages.items.multimodal.title'),
    desc: t('home.landing.advantages.items.multimodal.desc'),
  },
  {
    id: 'failover',
    icon: 'shield',
    iconWrapClass: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
    title: t('home.landing.advantages.items.failover.title'),
    desc: t('home.landing.advantages.items.failover.desc'),
  },
  {
    id: 'billing',
    icon: 'creditCard',
    iconWrapClass: 'bg-violet-500/10 text-violet-600 dark:text-violet-400',
    title: t('home.landing.advantages.items.billing.title'),
    desc: t('home.landing.advantages.items.billing.desc'),
  },
])

const quickStartSteps = computed(() => [
  {
    num: '01',
    title: t('home.landing.steps.step1.title'),
    desc: t('home.landing.steps.step1.desc'),
  },
  {
    num: '02',
    title: t('home.landing.steps.step2.title'),
    desc: t('home.landing.steps.step2.desc'),
  },
  {
    num: '03',
    title: t('home.landing.steps.step3.title'),
    desc: t('home.landing.steps.step3.desc'),
  },
])

const comparisonRows = computed(() => [
  {
    id: 'pricing',
    dimension: t('home.landing.comparison.rows.pricing.dimension'),
    official: t('home.landing.comparison.rows.pricing.official'),
    platform: t('home.landing.comparison.rows.pricing.platform'),
  },
  {
    id: 'models',
    dimension: t('home.landing.comparison.rows.models.dimension'),
    official: t('home.landing.comparison.rows.models.official'),
    platform: t('home.landing.comparison.rows.models.platform'),
  },
  {
    id: 'stability',
    dimension: t('home.landing.comparison.rows.stability.dimension'),
    official: t('home.landing.comparison.rows.stability.official'),
    platform: t('home.landing.comparison.rows.stability.platform'),
  },
  {
    id: 'control',
    dimension: t('home.landing.comparison.rows.control.dimension'),
    official: t('home.landing.comparison.rows.control.official'),
    platform: t('home.landing.comparison.rows.control.platform'),
  },
])
const userInitial = computed(() => {
  const user = authStore.user
  if (!user || !user.email) return ''
  return user.email.charAt(0).toUpperCase()
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  safeLocalStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = safeLocalStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

watch(
  [currentQuery, currentPath, isAuthenticated],
  ([query, path, authenticated]) => {
    if (!authenticated) {
      captureAffiliateReferralFromQuery(query, path)
    }
  },
)

onMounted(() => {
  initTheme()
  if (!isAuthenticated.value) {
    captureAffiliateReferralFromQuery(currentQuery.value, currentPath.value)
  }

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.bg-grid-pattern {
  background-image:
    linear-gradient(rgba(20, 184, 166, 0.05) 1px, transparent 1px),
    linear-gradient(90deg, rgba(20, 184, 166, 0.05) 1px, transparent 1px);
  background-size: 56px 56px;
}

:global(.dark) .bg-grid-pattern {
  background-image:
    linear-gradient(rgba(45, 212, 191, 0.04) 1px, transparent 1px),
    linear-gradient(90deg, rgba(45, 212, 191, 0.04) 1px, transparent 1px);
}

@keyframes pulse-ring {
  0% {
    transform: scale(0.8);
    opacity: 0.8;
  }
  100% {
    transform: scale(2.2);
    opacity: 0;
  }
}

.pulse-dot::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 9999px;
  background-color: #10b981;
  animation: pulse-ring 1.8s cubic-bezier(0.215, 0.61, 0.355, 1) infinite;
}
</style>
