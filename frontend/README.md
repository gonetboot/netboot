# The interface

Vue 3 with TypeScript, Pinia and Vue Router, drawn with Bootstrap compiled from its
Sass. The build goes into `../build/spa`, which the server takes in when it is
compiled.

```bash
npm ci
npm run dev           # with a server on 127.0.0.1:8080, at http://localhost:5173
npm run check         # everything below but the browsers, at the same time
npm run typecheck
npm run structure     # that each folder uses only those it may
npm run license       # that each file names the licence
npm run lint          # lint:fix mends what it can
npm run format        # format:check only looks
npm test              # with its coverage. test:watch goes on as you write
npm run build
npm run e2e           # in Chromium, Firefox and WebKit, with what make build-for-tests built
```

The browsers come with `npx playwright install chromium firefox webkit`. The last one is what
Safari is made with, and every browser on an iPhone.

## Where things are

```text
index.html            the page, with the script that sets light or dark before the first frame
src/
  main.ts, App.vue    how it starts, and what is around every page
  content/            what is written once: names, the menu
  api/                http.ts, the one place that asks the server, and types several features read
  utils/              plain functions
  stores/             what the whole interface knows: who is signed in, what runs, what was said, what is uploaded
  composables/        useLoad, useAction and what else several features share
  components/         what several features draw
  features/<name>/    a part of the interface: its pages, its api.ts, its components and tests
  views/              pages that belong to no part
  plugins/            what is put in as it starts
  router/             the addresses, and who may go to them
  styles/             all of the Sass
e2e/                  tests in real browsers
scripts/              the checks of the arrangement and the licence
```

A folder uses only those above it in this list: `content`, `api`, `utils`, `stores`,
`composables`, `components`, then `features`, `views` and `plugins`, then `router`.
Nothing uses `main.ts` or `App.vue`, and nothing goes round in a circle.
`npm run structure` sees to it, and the build runs that.

Each page has a script of its own, which is fetched when the page is first gone to and is named
after what is in it. A tab that was open while Netboot was updated knows only the old names, so
the browser loads the address anew there (`router/scripts.ts`).

## Where a new thing goes

| | |
|---|---|
| A page | `features/<name>/<What>View.vue`, with a line in `router/routes.ts` |
| Something asked of the server | the `api.ts` of the feature that asks. A type two of them read goes to `api/types.ts` |
| A component | the feature's `components/`, and `src/components/` once a second one needs it |
| What more than one page knows | a store |
| Logic with state | a `use…` in the feature's `composables/`, or in `src/composables/` |
| A colour | `styles/_tokens.scss`, once for light and once for dark |
| A test | `__tests__/` beside what it tests |

## Who sees what

A page is for whoever is signed in. One with `meta.role` takes that role or a higher
one, and only those with `meta.door` are there for nobody. `router/guards.ts` leads
everybody else to the right place. It keeps nobody out: the server does that.

Somebody can be given another role while a page is open, or somebody else can sign in in
another tab. The status, which every page reads every few seconds, says who asks, and the
page begins anew then (`check` in `stores/session.ts`). For the same person that waits until
nothing on it is unsaved.

## How it is drawn

What Bootstrap has goes by its name there, drawn our way in `_theme.scss`: a tile is a
`.card`, a word beside a name a `.badge`, a note an `.alert`. What it does not have
begins with `nb-`. Components have no styles of their own, so that a class is looked
for in one place.

| In `styles/` | |
|---|---|
| `_tokens.scss` | Every colour, for light and for dark. `nb-blue` and the like colour a picture |
| `_variables.scss` | Sizes, and where a tablet (1000 px) and a phone (600 px) begin |
| `_theme.scss` | Bootstrap's parts, drawn our way |
| `_frame.scss`, `_door.scss` | What is around a page, with a menu and without |
| `_tiles.scss`, `_forms.scss`, `_pictures.scss`, `_windows.scss` | What is on one |
| `_addresses.scss` | The map of a network's addresses |
| `_machines.scss` | Machines in their groups and as a list, and the page of one |
| `_workbench.scss` | Answer files in their list, and the editor that they are written in |
| `_cut.scss`, `_settings.scss` | An answer file in its parts, and one of them as the fields of a form |
| `_overview.scss` | The board of the overview, and its bars. How wide each tile is there comes from `features/overview/layout.ts` |

What a phone has otherwise stands beside what it changes. What is in a tile goes by the
room of that tile (`@container`) and not by the width of the page: beside the menu, two
columns of tiles can have less of it than a phone.

A window is the browser's own `<dialog>`: it keeps the keyboard in it, closes with
Escape, and gives the focus back. Where what had the focus is gone, the page has it
(`useLostFocus`). A menu that opens is Bootstrap's dropdown.

Answer files are written in CodeMirror, which only their pages load. It makes a
`<style>` for itself. The policy of the page allows that to nobody but who has the pass
that the server puts into `index.html` each time it sends it (`csp-nonce`). The colours
of a file are worked out in `utils/paint.ts`, for the editor and for `CodeLines`.

What pages are made of is in `components/`:

| | |
|---|---|
| `PageHeader`, `PageHero`, `PageBack` | The head of a page, that of a page about one thing, and the way back |
| `AppSearch` | The one search, which stands in the head of a page that says `find`. `utils/search.ts` makes rows of what the server finds |
| `BaseTile`, `BaseRow` in `.nb-rows` | A card, and one of a list, with what can be done with it. A card that has a `.stretched-link` in it is pressed as a whole |
| `FoldTile` | A card with what is seldom wanted, folded away until somebody opens it |
| `BaseLoaded` | What a `useLoad` reads: its shape until it is there, or why it cannot be read and a way to try again |
| `BaseWindow`, `AskWindow`, `MakeWindow` | A window, one that asks first and says all that will change, and one that makes something and shows it meanwhile |
| `CannotDelete` | The window that says why something can’t be deleted yet: the machines, and the groups, that still need it |
| `SentWindow` | The window with what a machine would be sent: its boot script, and its answer file |
| `BaseField`, `AreaField`, `SelectField`, `CardChoice`, `BaseTick`, `BaseSwitch`, `CopyField` | What forms are made of. Another kind of field begins with `BaseLabelled` |
| `PictureChoice`, `NamesAndValues`, `DiskField` | One of several by its picture, names with a value each (such as the variables of an answer file), and the two variables that say which disk |
| `BootChoice` | What a machine boots, or all of a group, by the icons of the boot entries |
| `DraftForm` with `useDraft` | A page whose fields are saved together: the bar that counts what was changed, and the question whether to leave it behind. Somebody else can save the same thing meanwhile, and what they changed stays. Where a field holds several things, such as variables, its page says how it is read (`read`): that is done once more right before it is saved, and `utils/merge.ts` puts the two together |
| `SaveBar`, `AskBeforeLeaving` | These two by themselves, for a page that is no form |
| `BasePills`, `FindField` with `useAsked` | Which of a list are shown, and what is looked for in it. Both are in the address |
| `BaseSegments` | Ways to look at the same thing, each with how much there is to see (`count`) if that matters |
| `BaseMenu` with `MenuItem` | What is seldom wanted, behind a ⋯ |
| `MachineApp`, `BaseApp` in `.nb-apps` | A machine as it is met everywhere, with its name and a word under it, and the same for something else |
| `MachinePicture`, `SystemPicture`, `FolderPicture`, `SheetPicture` | A machine as it is doing, what machines boot, a group of machines, and an answer file |
| `BasePicture`, `PersonPicture`, `BaseChip`, `RoleChip` | Other pictures, and words beside a name |
| `EventRow` | Something that happened to a machine, as one of a list. The words are in `content/events.ts` |
| `AddressMap` | The addresses of a network, a square each, with a key. For a page about one machine it rings that machine's (`me`) |
| `BaseNote`, `BaseSteps`, `CodeLines` | A line to read first, how far something is, and a script or a file to read, in the colours of its `format` |
| `NotRunning` | What this server is meant to run and does not, with why and a way to try again. What the menu says of that, and of bootloaders that are missing, comes from the same store, `status` |
| `BaseEmptyState`, `BaseNothing` | A page with nothing in it, and a tile with nothing in it |
| `DoorTile`, `SignInForm` | The tile of a page without a menu, and what somebody signs in with. The settings show both as people see them |
| `SigningIn`, `SignInAgain` | Signing in with that form, and the window for it over a page with something that is not saved when a session ends |

A page that shows what is going on reads it again every few seconds with `useKeepUp`.

## How it is tested

`openApp` in `src/__tests__/app.ts` opens all of it at an address, with a server that
gives the answers a test has for it. Most of what somebody can do is best tried like
that. What takes a real browser or the real server is in `e2e/`. Each browser has a server
of its own there, which no other computer can reach. Its tests share that and begin signed
in as alice, so one that ends sessions or changes a password becomes somebody else first
(`people` in `e2e/test.ts`). What a test adds gets a name that is not the beginning of another
test's, or a locator finds both. A setting of the server is changed by one test only, and a
test about everything on a server starts one for itself (`ownServer`). Each server gets its
systems from a mirror that is started with it (`e2e/mirror.mjs`), and nothing from the
internet. Whoever has no password of its own is vouched for by a directory and two providers
that are started with it as well (`testsupport/providers`).

## Held back

| | At | Because |
|---|---|---|
| `typescript` | 6.0 | typescript-eslint takes no newer one yet |
| `sass` | 1 | Vite takes no newer one yet |
