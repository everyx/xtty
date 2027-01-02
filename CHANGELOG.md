# Changelog

## [0.5.0](https://github.com/everyx/xtty/compare/v0.4.0...v0.5.0) (2027-01-02)


### ⚠ BREAKING CHANGES

* **config:** xTTY now reads config.toml and themes from NSGo's app-scoped config directory (for example $XDG_CONFIG_HOME/io.github.everyx.xtty on Linux) instead of ~/.config/xtty. The old path is no longer read or migrated; xTTY is still 0.x.

### Features

* **app:** animate tab states and reuse NSGo button styles ([3d3a197](https://github.com/everyx/xtty/commit/3d3a197fe77b0514efb59e8f543c3e333c564fa7))
* **app:** draw terminal rounded-corner border ([38d7425](https://github.com/everyx/xtty/commit/38d74252866edb2254c1b008767eaef9a1f1d418))
* **config:** move config and themes to NSGo ConfigDir ([92d55d3](https://github.com/everyx/xtty/commit/92d55d3995cb1d5058c5ad55be73610cea7b2ad0)), closes [#41](https://github.com/everyx/xtty/issues/41)
* **design:** add design tokens and migrate chrome metrics ([2f92a2d](https://github.com/everyx/xtty/commit/2f92a2d4813dd061f5eaaa69efed346d752bc259)), closes [#53](https://github.com/everyx/xtty/issues/53)
* **design:** apply chrome motion and radius convergence ([8b4ea67](https://github.com/everyx/xtty/commit/8b4ea6780740d5b1cf9c721a63a02fa84085e16d)), closes [#53](https://github.com/everyx/xtty/issues/53)
* **dock:** add split divider state feedback ([68d4a36](https://github.com/everyx/xtty/commit/68d4a36f8be6ccd2f95fdc91c03bd69727ebab93)), closes [#56](https://github.com/everyx/xtty/issues/56)
* **sidebar:** add hover and drag feedback to resize strip ([7549efc](https://github.com/everyx/xtty/commit/7549efc5dd8c7e81337f6be07882f89886c5b768)), closes [#55](https://github.com/everyx/xtty/issues/55)


### Bug Fixes

* **app:** clear pane fade state on close ([0d62d78](https://github.com/everyx/xtty/commit/0d62d78e06731e8474a222a43529930886fec148))
* **app:** drop hidden resize strip padding in fullscreen reveal ([d9d6fb0](https://github.com/everyx/xtty/commit/d9d6fb019f665db05849d618642911452eb8f3a3))
* **deps:** upgrade NSGo to v0.8.0 ([a4984ba](https://github.com/everyx/xtty/commit/a4984ba86146d4d81dbb4d91ac07e67ea3152b41))
* **deps:** upgrade NSGo to v0.8.1-nightly.20270102 ([e24a29f](https://github.com/everyx/xtty/commit/e24a29f3c92ac20c4047aa32d728edca382c5964))
* **resize:** unify divider lines at a stable 2pt ([3abffb5](https://github.com/everyx/xtty/commit/3abffb5db3c6a07bf57f54db939d6da6583b752b))

## [0.4.0](https://github.com/everyx/xtty/compare/v0.3.0...v0.4.0) (2026-12-27)


### Features

* **intent:** implement Terminal Intent D-Bus launch interface ([bda39af](https://github.com/everyx/xtty/commit/bda39af0bcbb697979652c4480301580a0c9338e)), closes [#43](https://github.com/everyx/xtty/issues/43)
* **keys:** add sidebar toggle and remove split shortcuts ([c7535d9](https://github.com/everyx/xtty/commit/c7535d99d7318d871062257ed4e8a25a1b9be044)), closes [#49](https://github.com/everyx/xtty/issues/49)
* **launch:** run commands for xdg-terminal-exec ([d54c161](https://github.com/everyx/xtty/commit/d54c161d81b8008870615aab38a130c38b9f8d69)), closes [#44](https://github.com/everyx/xtty/issues/44)
* **tabs:** extend inactive tab titles across the full tab ([4fd8435](https://github.com/everyx/xtty/commit/4fd84351b31423ee430174b8ddd17f573e468cd9))
* **tabs:** fade overflowing tab titles instead of ellipsis ([d1c6a34](https://github.com/everyx/xtty/commit/d1c6a347b6cd9952ab523cda68f1d6512ca8573c))
* **tabs:** scroll overflowing tab list with fading edges ([d13059b](https://github.com/everyx/xtty/commit/d13059b2145795428f11c1a49d25463525b875b5))
* **terminal:** wire Linux primary selection and middle-click paste ([95bebf0](https://github.com/everyx/xtty/commit/95bebf0246b5177cf0590b275944b39c24139a1a))


### Bug Fixes

* **deps:** upgrade NSGo to main 707d942ea ([d1e0a4e](https://github.com/everyx/xtty/commit/d1e0a4eb27063f0da3d76867cd27463c4f7804a8))
* **tabs:** return to most recently active tab on close ([7e3f83e](https://github.com/everyx/xtty/commit/7e3f83e9e8fd2ea7ae7f7746e7de01e7c2882205))

## [0.3.0](https://github.com/everyx/xtty/compare/v0.2.0...v0.3.0) (2026-12-22)


### Features

* **fullscreen:** add F11 fullscreen and hide the sidebar ([df35e96](https://github.com/everyx/xtty/commit/df35e96526fa5268de25faace03d5fe30a352c3f))
* **theme:** add Ghostty palette selection and --list-themes ([2f925e6](https://github.com/everyx/xtty/commit/2f925e60196c9de0cd4cd316f7e1de917355e9a8))


### Bug Fixes

* **deps:** upgrade NSGo to main b271391cc ([d178b42](https://github.com/everyx/xtty/commit/d178b42e95b46d327445adbd34657d1ae2753bbe))
* **deps:** upgrade NSGo to v0.7.1-nightly.20261218 ([04c0a9e](https://github.com/everyx/xtty/commit/04c0a9efacce6806ab6d864b0cf1a0093fec2c0c))
* **hud:** report post-layout grid and announce size pill ([d3961d7](https://github.com/everyx/xtty/commit/d3961d7a5c72933046a827fd79a891a878af5c2c))

## [0.2.0](https://github.com/everyx/xtty/compare/v0.1.0...v0.2.0) (2026-12-18)


### Features

* **cli:** generate shell completions with Cobra ([dfcda22](https://github.com/everyx/xtty/commit/dfcda22828606d33fec785beb616394de76d7ea0))
* **cli:** open terminals from a working directory ([44d2978](https://github.com/everyx/xtty/commit/44d2978fc4b621123d33d8881abe25443666d54a))
* **hud:** centre the size pill and show divider shares while dragging ([a232f8a](https://github.com/everyx/xtty/commit/a232f8a3894e7a935d306cc2f120dd2348762a43))
* **tabs:** close tabs on middle click ([eebbd11](https://github.com/everyx/xtty/commit/eebbd112dbe6e7ac2ae2774eeb0a44adb73d2167))
* **tabs:** drag tabs between windows ([8004a4b](https://github.com/everyx/xtty/commit/8004a4b5315a39da69bfa4c9f37b8294afe2bac2))
* **tabs:** drag to reorder tabs in the same window ([e811622](https://github.com/everyx/xtty/commit/e81162263968ecbf9b12f1eb38f75444bbaf92c3))
* **terminal:** insert dropped file paths at the cursor ([f9b9560](https://github.com/everyx/xtty/commit/f9b95606a4668d115f931b1f89d0076aae559925))


### Bug Fixes

* **a11y:** follow tab titles in the terminal's accessibility label ([218dceb](https://github.com/everyx/xtty/commit/218dcebe829eba609b32f2f84c2c19203d257406))
* **arch:** skip installers in the desktop-generation nsgo build ([986b412](https://github.com/everyx/xtty/commit/986b412e590caf0cd02b39a127bd18c8e47d4874))
* **hud:** skip size pill when a window first opens ([de42948](https://github.com/everyx/xtty/commit/de4294855d1a082263077034406df9b48c164d73))
* **keys:** move split focus to Ctrl+Alt+arrows, return Alt+arrows to programs ([f08897a](https://github.com/everyx/xtty/commit/f08897a74499561b1fafef261c57a5f40d359ba2))
* **sidebar:** keep the resize strip below the controls row ([0be2645](https://github.com/everyx/xtty/commit/0be2645b8cd264e889bb736669b83bf54e6e52b2))
* **tabs:** harden cross-window drag session teardown ([98ed483](https://github.com/everyx/xtty/commit/98ed483f254c7d6d61f5e7fd41c4f50542a9b93e))
* **tabs:** insert UI new tabs after the active tab ([aa218fd](https://github.com/everyx/xtty/commit/aa218fd24b52983c43080c73bf6bb84c438bb7f8))
* **tabs:** migrate drags to NSGo's explicit drag session API ([9ab98d7](https://github.com/everyx/xtty/commit/9ab98d7001eff28a3894d9853c4049ed36bbbdcd))
* **terminal:** keep background jobs alive when closing tabs ([9b0ff3d](https://github.com/everyx/xtty/commit/9b0ff3d606aa9010bab1f5e1ee7475c381c2e426))
* **windows:** inherit previous active window's live size ([e1e5e1e](https://github.com/everyx/xtty/commit/e1e5e1e860b0e82d4d671fb75931268edf2b9460))
* **windows:** open windows from the app anchor so they outlive their creator ([2829dbc](https://github.com/everyx/xtty/commit/2829dbc8f92c2e16c9c8069836569501daf124f5))
* **windows:** title bars, sidebar widths and reopen for new windows ([169ac37](https://github.com/everyx/xtty/commit/169ac3720dfcf2c6ad7db3821d6c0ecca6c428fd))

## 0.1.0 (2026-12-14)


### Features

* initial xTTY terminal emulator ([dfbd2e8](https://github.com/everyx/xtty/commit/dfbd2e889eae5b4d67c472b0b8cb16027d3c277d))
