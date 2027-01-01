# Changelog

Versions follow `major.minor.patch`: small features and fixes bump the patch
version, while larger feature changes bump the minor version. The version is
defined in `cmd/vitrine/version.go`; releases are tagged manually.

## Unreleased

- Keep files and folders apart in packages if their names differ only in a
  backslash. It is written as `_` in TAR and ZIP files, so `a\b.txt` and
  `a_b.txt` got the same name, and one replaced the other when they were
  unpacked. Now the name that has to be changed gets a number, like
  `a_b (2).txt`.
- Do not play a file whose preview was closed, or left for the next file, before
  it was loaded. The sound started afterwards, and there was no player on the
  page to stop it.
- Show all subfolders in the tree after a search. They were missing in folders
  that were not opened yet and in which the search had found two files.
- Open the right folder if the address has a query or a fragment with a slash,
  like `/docs/?ref=photos/2026`, or is written in another way, like `/%64ocs/`.
  The page showed an empty folder, or even another one.
- Keep the list, and say so, if a folder can't be loaded again. It was shown as
  empty when there was no connection, or an error page of a proxy.
- Show the new size, time, and thumbnail of a changed file when its folder is
  opened again, and with `autorefresh`. Until now this took a reload of the
  page.
- Ignore an answer that comes after a later one for the same folder. It brought
  back an older list, and new files could be listed twice. "Loading..." and "no
  match" do not stay on the page of another folder any more either.
- Find names of any length with the advanced search. With more than 64
  characters it searched for nothing and said "no match". Regular expressions
  that are not valid and searches without an answer of the server get a message
  of their own now (in the API `ERR_PATTERN`), also in the filter.
- Stay on the page and tell the reason if files can't be downloaded as a
  package: too many downloads at the same time, or a selection that is too
  large. The page was replaced by a line of JSON. The API answers `ERR_BUSY`
  with status 429 and `ERR_TOO_LARGE` instead of `ERR_FAILED`.
- Select the files that are under the rectangle of the mouse. After the window
  was resized, the list sorted, or a file added by `autorefresh`, other files
  than these were selected, and downloaded.
- Show the plain list, and try again, if the page can't get its settings when it
  is opened, for example while the server restarts. It stayed blank.
- Refuse a configuration file with only `null` in it, like other files with a
  mistake. A translation like this in `l10n/` ended the program, also while it
  was running.
- Show a folder after 10 seconds at the latest if the sizes of its subfolders
  take long (`foldersize`). There was only a limit for each of them, so many
  slow ones held up the page for minutes. The missing sizes come with the next
  refresh. The page itself no longer waits for them, and visitors who come at
  the same time share one calculation.
- Ask again for thumbnails if the connection is lost for a moment. They were
  missing until the page was loaded again.
- Show new folders in the tree after a refresh, and remove deleted ones. It only
  changed when another folder was opened.
- Filter and search for a text that is pasted with the mouse, dictated or
  suggested by a phone. Nothing happened until a key was pressed.
- Keep the order that a visitor chose if the default is descending
  (`sort.reverse`). An ascending order was turned around by every refresh and in
  every folder. A changed default now also reaches visitors who never chose an
  order.
- Answer `/-/ready` with 200 when several probes come at the same moment. All
  but the first one got a 503, as if the shared directory were gone.
- Tell in the preview when a file could not be loaded. Without a connection the
  text preview was empty, and a package or an archive "can't be read"; for a
  text file that was deleted it showed the error of the server as its content.
- Show the length of an audio file with its hours (`1:05:00` was `5:00`), and no
  longer 30 minutes too much in time zones like the one of India.
- Open a folder in a new tab with a click while Ctrl or Cmd is held, in the
  tree, the path and the list, and in a new window with Shift. It was opened in
  the same tab.
- Tell that a folder is no longer available if it was deleted while the page was
  open. It was shown as "empty".
- Ask again for the language of the page if the request for it failed. The page
  stayed English until it was loaded again.
- Show the text of a Markdown file that can't be rendered, for example with
  thousands of nested quotes, instead of a spinner without an end.
- Update a filtered list with every refresh, too: new files that match were
  missing, and deleted ones stayed. The info panel no longer keeps showing a
  file that is gone.
- Show the size of a folder with `foldersize.type` `shell-du` even if one of its
  subfolders can't be read. It was missing.
- Keep `.tar` and `.zip` at the end of long names. A package of a folder with
  about 200 characters in its name was saved without them.
- Stay logged in to the admin page of one instance when you log in to another
  one on the same host, with another port or base path. They used the same
  cookie.
- Read configuration files with a comment behind a text that ends with a
  backslash (`"x\\" // ...`). They were refused although they are valid.
- Keep the current list of a folder when an older answer for one of its
  subfolders comes late. Each answer also has the content of the folders above,
  so files that were renamed or deleted meanwhile came back. This also goes for
  the answers for the tree and the search.
- Open the page of a folder that got an `index.html` while the list was open.
  The page said that the folder is no longer available. With a refresh, its link
  and icon change now in the list, the tree, and the path, and change back when
  the file is removed.
- Remove the deleted subfolders of an open folder from the tree, also when
  another folder is shown. A folder whose last subfolder was deleted gets its
  arrow back with the next one.
- Keep names in packages short enough to unpack them. The number that is added
  when two names differ only in a backslash made names of up to 255 bytes too
  long for most file systems ("File name too long"). The part in front of the
  number is cut off now, and the extension stays.
- Find emoji and rare Chinese characters, like in `𠮷野家`, with the advanced
  search. It split them into halves that match nothing.
- Tell that a text file could not be loaded also if the page with the error is
  longer than `preview-txt.maxSize`. Its beginning was shown as that of the
  file.
- Update the bundled `marked` to 18.4.5: fixes for lists, link definitions, and
  addresses that are written without markup in Markdown. Names with an
  underscore in the last two parts, like `www.my_site.com`, are no longer turned
  into links.
- Update the packages that only build the frontend, among them `glob` 15.0.20
  and `minimatch` 11.0.31. It fixes patterns that take very long
  (GHSA-p9q2-3w37-w9wr), which vitrine was not affected by.

## 0.9.4 - 2026-12-27

- Show the country of the visitor in the access log, if a trusted proxy like
  Cloudflare tells it. So the log shows whether the address and the country reach
  vitrine.

## 0.9.3 - 2026-12-27

- Count opened folders and downloads with Google Analytics from the server, also
  for visitors whose browser blocks its script. It is off by default and needs an
  API secret in `VITRINE_GA_API_SECRET`. The events `vitrine_folder` and
  `vitrine_download` have no IP address, browser, or cookie, only the country if a
  trusted proxy like Cloudflare tells it.
- Load the script of Google Analytics through vitrine with `google-tag-id.proxy`, so
  browsers that only block the hosts of Google count again. The IP address and the
  country of the visitor are passed on, cookies are not. It is off by default.
- Forget the settings of a visitor 30 days after their last change, like the view,
  the color scheme, and the language. Until now they were kept in the browser
  forever. Settings of older versions last for 30 days from the first visit on.
- Load the subtitles of a video from its folder: SRT and WebVTT files with the same
  name, also with a language like `film.en.srt`. Older encodings like GB 18030,
  Big5, and Shift JIS are recognized. Set `preview-vid.subtitles` to `false` to
  disable it.
- Start videos without sound. Once a visitor switches it on, their choice and the
  volume are kept like the other settings. Set `preview-vid.muted` to `false` to
  start with sound again.
- Compare the SHA-256 of a file with the lists in its folder: `SHA256SUMS`,
  `*-CHECKSUM`, `*_checksums.txt`, and `<file>.sha256`, in the formats of
  `sha256sum`, BSD, and OpenSSL. The panel shows whether it is the same.
- Show the camera, lens, time, aperture, shutter speed, and ISO of a photo with a
  button in the bar of the preview, for JPEG, HEIC, AVIF, TIFF, PNG, WebP, and RAW
  files. The place is not shown. Set `preview-img.photoInfo` to `false` to disable
  it.
- Close a preview with the back button, or the back gesture of a phone. The
  folder below it was left instead, and the preview stayed open above the other
  one.
- Open large folders in about half the time. For each file the page counted all
  the files of the folder again, so the time grew with the square of their number.
  10,000 files took 11 to 13 seconds until they were shown, now 6.5.
- Show the page in Chinese for browsers set to `zh`, `zh-HK`, `zh-MO`, `zh-SG`, or a
  code with the script, like `zh-Hans-CN`, in Brazilian Portuguese for `pt`, in
  European Portuguese for its other regions, and in Norwegian for `no` and `nn`.
  They all got the default language. Filipino (`fil`) got Finnish, because only
  the first two letters were compared.

## 0.9.2 - 2026-12-26

- Show Chinese, Japanese, and Korean in fonts made for the language. Chrome on
  Windows used SimSun and similar fonts for source code, and for Chinese names on
  a page in English, and one name could be a mix of two fonts. The fonts are
  added to `view.fonts` and `view.fontsMono` in front of the generic font.
- Swipe to the left or right in a preview for the next or previous file on touch
  screens. Below a width of 768 px there were only the small buttons of the bar.
  Swipes in PDF files, web pages, and players do not count, and neither do those
  on wide blocks of code, on zoomed images, and from the edge of the screen.
- Show the details of packages of pacman on click, which Arch Linux and MSYS2 use,
  like those of the other formats. `*.pkg.tar.zst`, `*.pkg.tar.xz`, and
  `*.pkg.tar.gz` files have a type (`ar-pkg`) and an icon of their own. Optional
  dependencies are listed as "Suggests".
- Say when a search is incomplete. The server stops after 10,000 entries, 32
  levels of folders, or 2 seconds, and the page showed the results, or "no match",
  as if it had looked everywhere.

## 0.9.1 - 2026-12-26

- Show the details of ipk packages on click, which OpenWrt used up to 24.10 and
  Yocto still uses: version, license, description, dependencies, and so on, like
  those of rpm, deb, and apk packages. OpenWrt puts them at the end of the file,
  so the server reads all of it, up to 16 MiB; the details of larger packages are
  not shown. `*.ipk` and `*.opk` files have a type (`ar-ipk`) and an icon of their
  own.
- Show the license of a deb package that names one.
- Show long names in the info panel in up to three lines. They were cut off at the
  edge of the window. The QR code below stays in its place.
- Add an example with Docker Compose and alerts for Prometheus to the README,
  tested with Prometheus 3.17.

## 0.9.0 - 2026-12-26

- **Breaking:** Remove custom headers and footers (`_vitrine.header.html`,
  `_vitrine.footers.md`, and so on) with the option `custom`. Put the text of a
  folder into its `README.md`. There is no replacement for HTML, for a text above
  the list, and for a text that also appears in all subfolders. The old files
  stay hidden by the default `view.hidden`, and `vitrine validate` warns about the
  option.
- Security: remove forms, input fields, and buttons from Markdown files. A file
  could show a login form that sends the password of a visitor to another server.
  The checkboxes of task lists stay.

- Show the file `README.md` of a folder below its list. Only this exact name is
  used. The first 100 KB are shown, images from other servers become links, and
  search and filter results hide it. Set `readme.enabled` to `false` to switch it
  off. The new text is translated by machine, corrections are welcome. See the
  README.
- Add metrics for Prometheus: requests, traffic, running and refused operations,
  thumbnails, and the state of the shared folder and the configuration. They are
  off by default and have an address of their own, `-metrics-listen` or
  `VITRINE_METRICS_LISTEN`. See the README.
- Add the option `external.allowedHosts`, a list of hosts like `img.shields.io` or
  `*.example.com`. With a list, Markdown and HTML files only load images, audio,
  video, and (HTML) styles and fonts from these hosts. A `README.md` below a list
  then shows their images, too, and opened files no longer load content from
  everywhere. Without a list, nothing changes. Scripts never run, whatever the
  list says. See the README.
- Show the names of the buttons in the top bar and of those for the view, the size,
  and the color scheme in the menu when the mouse is over them or the keyboard
  focuses them, like in the previews. Set `view.tooltips` to `false` to switch
  them off, also in the previews.
- Move the language to the end of the menu.
- The slider for the size only has the steps that change something in the current
  view. Two thirds of it had no effect in the details, and a third in the other
  views.
- Every view has five sizes by default: 20, 30, 40, 60, and 80 px in the details,
  40, 60, 80, 110, and 140 px in the grid, and 80, 110, 140, 180, and 240 px for
  the icons. The smallest ones did not change. The largest ones of the grid (160)
  and of the icons (300) did not fit on a phone, and thumbnails were blurry above
  240. If the configuration has the old list in `view.sizes`, remove it to get
  this; the grid now ends at 140 with every list.
- The slider keeps its place when the view changes. The size in pixels was kept,
  so the largest details turned into the smallest icons. A stored size that is
  not in the configuration any more gives the nearest one, not the default.
- Icons of folders and of files without a thumbnail grow with the size of the
  view, half as fast as thumbnails. They stayed at 40 px. If the configuration
  has `"maxIconSize": 40`, remove it to get this; a number still limits the size.
- The first value of `view.sizes` is the default size, as documented. It was
  always the smallest one.
- Opening the search closes the filter, and the other way around. Both replaced
  the list without knowing of each other: a filter looked at the folder, not at
  the results of the search, and a late answer of the search replaced the
  filtered list.
- The filter and the search are at the right end of the top bar, and their input
  opens to the left. The buttons and the path stay where they are, and on phones
  the input no longer ends outside the window. The button for downloads is
  beside them.
- A path that is too long for the top bar is cut off at its end. The names that
  did not fit were left out, the current folder first.
- Better layout of Markdown files in the preview: tables have borders, and
  headings, lists, and quotes have more space.

## 0.8.0 - 2026-12-25

- Make the page accessible: every control works with the keyboard and shows the
  focus, `Space` selects a file, and `Esc` closes the menu, the search, and the
  filter. Screen readers get names, states, landmarks, and a message when the
  list changes. A preview keeps the focus until it is closed. Stronger colors and
  no fading if the system asks for that. The new texts are translated by machine,
  corrections are welcome. See the README.
- Darker default colors for column titles, links, hovered files, messages, and
  the hint in empty folders, so that they are easier to read. Selected files have
  a light blue background (dark blue in the dark color scheme) with a stronger
  box, and their icons stay visible. The colors of source code did not change.
- Show the SHA-256 of a file with a new button in the bar of the previews, to
  check a download. The server calculates it in the background and shows the
  progress. Set `checksum.enabled` to `false` to switch it off. The new texts are
  translated by machine, corrections are welcome.
- Show the name, size, and date of files without a preview on click, like disk
  images, Office documents, and tar files. Before, a click downloaded them, now
  there is a download link. Clicks with `Ctrl`, `Cmd`, or `Shift` are left to the
  browser. Set `preview-file.enabled` to `false` to download files on click as
  before.
- Show HTML files inside of vitrine on click, without running their scripts, as
  before in a tab of their own. Set `preview-html.enabled` to `false` to let the
  browser open them as before.
- Show RAW photos (CR2, CR3, NEF, ARW, DNG, RAF, ORF, RW2, PEF, and SRW) on click
  and as thumbnails, with the JPEG image that the camera stored in the file. The
  raw data is not developed, and no other program is needed. If you have your own
  lists of types, add `img-raw` to `thumbnails.img` and `preview-img.types`.
- Need less memory to scale large images for the preview.
- The lists of a package, like its dependencies, always start closed. Before,
  they were open if they had up to 12 entries.
- Hide the scroll bars of previews until they are used, except the ones of PDF
  files and web pages.

## 0.7.0 - 2026-12-24

- **Breaking:** Refuse unsalted SHA-512 hashes as `passhash`. They can be guessed
  very fast if the configuration leaks. With such a hash, vitrine starts as
  usual, but the admin login is disabled and `vitrine validate` reports an
  error. Before the upgrade, create a bcrypt hash with `vitrine passwd`.
- Show the content of ZIP, 7z, and RAR archives on click: a tree of the folders
  and files in it, with sizes and dates. Before, a click downloaded the
  archive, now the download button is in the bar of the preview. Archives with
  more than 1000 files and folders only show their number, change it with
  `preview-ar.maxFiles`. If the names in an archive are encrypted, there is
  only a message. Set `preview-ar.enabled` to `false` to download archives on
  click as before. Tar files are still downloaded, by design: they have no table
  of contents, so the whole file would have to be read and decompressed.
- Add icons for ZIP, 7z, and RAR files.
- Add icons for 37 kinds of source files, among them C, C++, C#, Java, Kotlin,
  Swift, TypeScript, Vue, SQL, JSON, YAML, XML, and Dockerfiles. They all had
  the same gray one. Languages that shared the type `txt-source` have their own
  now: `txt-cmake`, `txt-cs`, `txt-dart`, `txt-elixir`, `txt-gradle`,
  `txt-graphql`, `txt-groovy`, `txt-http`, `txt-kotlin`, `txt-lua`, `txt-nix`,
  `txt-objc`, `txt-perl`, `txt-proto`, `txt-r`, `txt-svelte`, `txt-swift`,
  `txt-terraform`, `txt-vsproj`, `txt-vue`, and `txt-zig`. The preview is the
  same as before. If you have your own `types.json`, add the types to it to get
  these icons.
- Use the hat of Red Hat as the icon for RPM packages, black on light pages and
  red on dark ones. The old one was a small, mostly black word that was hard to
  read in lists.
- Add the file type `ar-7z` for `.7z` files. They were of the type `ar-zip`, as
  were `.bz2`, `.lzma`, and `.z` files, which have the type `ar` now. If you
  have your own `types.json`, move these files as well: they are no ZIP
  archives, so a click on them would only show that they can't be read.
- Know about 210 more file names, so they have a matching icon: YAML, TOML, CSV,
  SQL, TypeScript, Kotlin, Swift, Lua, Dockerfile, checksums, XZ, Zstandard,
  Opus, EPUB, disk images, fonts, and others. A click also shows Objective-C, R,
  HTTP requests, JSON Lines, Jenkinsfiles, and Visual Studio projects, and,
  without colors, lock files, templates, and sources in Haskell, Clojure,
  Erlang, OCaml, F#, Visual Basic, Julia, Fortran, Pascal, assembly, and other
  languages. Batch files (`.bat`, `.cmd`) are scripts now (`txt-script`), so a
  click shows them as well. New types are `txt-checksum`,
  `txt-csv`, `txt-docker`, `txt-sql`, `txt-toml`, `txt-ts`, `txt-yaml`, `x-db`,
  `x-font`, and `x-torrent`. If you have your own `types.json`, it is used as it
  is.
- Show TypeScript files with the extensions `.ts` and `.mts` on click. Videos use
  them as well, so the page reads the first 1024 bytes: text is shown, a video
  is still downloaded. In lists, both have the icon of a video.
- Show the text of these source files on click, and of Java, PHP, Scala, TeX,
  RSS, SQL, and Maven files. CSV files are still downloaded, add `txt-csv` to
  `preview-txt.styles` to show them.
- Show only the beginning of text files above 1 MiB, with a note about it. The
  page loaded the whole file, which took several seconds for 10 MB. The new
  option `preview-txt.maxSize` changes the limit, 0 removes it. Downloads are
  always complete.
- Go by the extension for files like `installer.exe`, `install.tar.gz`, or
  `readme.png`. They were taken for text because of the start of their name, and
  a click loaded the whole file as text.
- Color source code with highlight.js, which knows the rules of each language.
  Before, all languages had the same ones: comments of SQL and Lua were not
  recognized, and an apostrophe in a comment or a lifetime in Rust turned the
  next lines into a string. The new file `js/highlight.js` (220 KB) is only
  loaded with the first source file that is opened. It works in the background
  and is stopped after 3 seconds; files above 200,000 characters have no
  colors. Before, a file of 200 KB blocked the page for more than 10 seconds.
  Code blocks in Markdown files need the name of their language for colors.
- Show the arrow in the folder tree only for folders that have folders in them.
  Every folder that was not opened yet had a pale arrow, and it disappeared
  after a click if there was nothing to open. The server now looks for a
  visible folder in the first 1000 entries of each folder and remembers the
  answer until the folder or the configuration changes; the arrow is still pale
  if these are only files. Hidden folders do not count. The items in the API
  have the new field `sub` for this.
- Show AVIF images that the browser can't decode. Chrome and Safari showed an
  empty checkerboard for some of them (12 bits per color, or a damaged file),
  and Firefox refuses others. The server now sends a JPEG image in these cases,
  or there is a message if it can't read the file either. This works for all
  types that ImageMagick converts, so `img-heic`, `img-tiff`, and others can be
  added to `preview-img.types` without setting `preview-img.size`.
- Don't lose clicks with `autorefresh`. Each refresh put all rows in again, also
  if nothing had changed, and a click at this moment had no effect. Now only new
  rows are moved.
- Correct "download" in Greek and "parent directory" in Croatian, and add the
  usual date format to Norwegian, Romanian, Serbian, and Turkish.
- Correct the colors of CMYK images in thumbnails. The color profile of the image
  was ignored, so they were too bright and garish. This needs ImageMagick, which
  is part of the Docker image.
- Correct the brightness of HDR images (AVIF and HEIC with PQ or HLG) in
  thumbnails, they were gray and pale. The thumbnails of all images are created
  again once after the upgrade.
- Refuse Debian packages whose metadata is split into more than 500 xz blocks.
  Such files are only made to use up memory.
- Let browsers keep the icons. Each page load asked the server again for every
  icon, although they only change with an upgrade. Their addresses now have a
  hash of all icons, so they are fetched once.
- Wrap long messages of the preview on phones. They were cut off on both sides,
  like the one for Android apps in many languages.
- Add a new favicon: a round glass case in graphite with a V that carries its
  shelf. The old one, a gray folder, was hard to see in dark tab bars and had a
  black background on the home screen of iPhones.

## 0.6.3 - 2026-12-24

- Add a dark color scheme. Pages follow the setting of the browser or operating
  system, so they turn dark with this version for visitors who have set that.
  Visitors can switch to light or dark in the sidebar, and their browser
  remembers it. The PDF viewer uses the same color scheme, printed pages are
  always light. With the new option `view.colorSchemes`, you choose the default
  and what visitors can select: `["light"]` keeps all pages as they were.
  Custom headers, footers, and stylesheets with fixed colors may need a change,
  see "Color scheme" in the README.
- Do not leave pages blank while the server of the fonts does not answer. They
  waited for up to a minute, now it is 0.2 seconds at most; then they use the
  fonts of the system, and fonts that arrive later replace them. The same
  applies to all stylesheets of other servers in `resources.styles`. Without
  JavaScript, pages no longer use these.
- Use the fonts of the system when Ubuntu is not available. Before, it was
  Roboto, Helvetica, or Arial, and a font with serifs without them: keywords
  like `sans-serif` and `monospace` in `view.fonts` and `view.fontsMono` had no
  effect.
- Add `display=swap` to the default address of the fonts, so text is visible
  while its font is on the way. If your `options.json` has a copy of the old
  address in `resources.styles`, replace it, see "Fonts" in the README.
- List folders as JSON for scripts: add `?json` to the address of a folder, or
  send the header `Accept: application/json`. See "JSON listing" in the README.

## 0.6.2 - 2026-12-23

- Show the details of packages in the format of apk-tools 3, which OpenWrt uses
  since version 25.12. Before, the preview only said that this version of the
  apk format is not supported. These packages are marked "APK v3".
- Mark packages of apk-tools 2 as "APK v2" instead of "Alpine". Other
  distributions use this format too, and all labels name the format now. For
  the same reason, the message for Android apps says "not a Linux package".
- Show the whole name of a long architecture in the details of a package, like
  `arm_cortex-a15_neon-vfpv4`.
- Show the description of an `.apk` file below the other details when it is
  longer than 300 bytes. It stood above them in larger letters and was cut off
  after 1 KB.
- Use much less processor time for crafted packages. A `.deb` or `.apk` file
  with many blocks that hold nothing kept a processor busy for more than
  2 seconds with every request, now it is 0.2 seconds.

## 0.6.1 - 2026-12-23

- Let slow clients receive the end of a download when vitrine is stopped in
  Docker: the network of the container disappears together with the process,
  which lost several megabytes that were still on their way. Downloads that
  need more than 9 seconds are still cut off; before it was 10 seconds, but
  that is when Docker kills the process.
- Show the selection box of the grid view in the upper right corner of a tile.
  In the left corner it covered almost a third of the icon. A long name ends in
  front of the box while it is shown.
- Close the sidebar after a click on one of its view modes. The size slider and
  the other settings keep it open.
- Keep the QR code of the info panel in its place. It moved when the panel
  changed between a file and the folder, and its size depended on the length of
  the address.
- Show files only once after a quick change of the folder. When the answer for
  the folder that was left came last, the next automatic refresh added all
  files of the current folder a second time.
- Show the custom header and footer together with the list. They came a moment
  later and pushed the list down, and the ones of the last folder stayed too
  long.
- Give the tree a fixed width of 250 pixels. It was as wide as its longest name,
  so the list beside it moved with every folder that was opened. Longer names
  end with an ellipsis, a tooltip shows them.
- Fit the columns of the list to the room beside the tree and the info panel
  from the start. In small windows the date covered the names until the window
  changed its size.
- Keep the panel with the details of a package in its place when one of its
  lists is opened or closed. It was centered again, so the line that was
  clicked moved away from the mouse.
- Keep the visible files in place when the automatic refresh adds or removes
  files above them.
- Use the `md` and `lg` breakpoints of Bootstrap 5.3 for the layout, and list
  them in the README. The tree is hidden in windows narrower than 768 pixels
  and the info panel in windows narrower than 992 pixels; it was 700 pixels for
  both, which left hardly any room for the list on tablets. Their buttons in
  the sidebar are hidden with them.
- Show the download button at the right end of the top bar. It appeared in
  front of the filter and search buttons and moved them and the breadcrumb with
  every first and last selected file.
- Add the time zone data to the Docker image, so that `TZ` works: it sets the
  time zone of the log and of the page for browsers without JavaScript. The
  default is still UTC.
- Complete the translations of all 35 languages. The new texts, mostly those of
  the package details, are machine translations; see the README for how to
  correct them.
- Translate the title of the info panel in the sidebar back to English when the
  language is changed to English.
- Show all thumbnails of a folder even if the server is busy. It works on two
  requests of a client at a time and refuses the others, and the page did not
  ask again: after a quick reload, or with several visitors behind one address,
  the thumbnails were missing until the page was loaded again. The same
  happened to the rest of a request that took longer than 30 seconds, for
  example in a folder with large scans. Pictures that are opened meanwhile wait
  too, instead of loading the original file.
- Show thumbnails and previews of lossy WebP images with full contrast. They
  were pale: black was dark gray and white was light gray.
- Convert the colors of images with a color profile (Display P3, Adobe RGB and
  others) to sRGB for thumbnails and previews. The profile was ignored, which
  changed the colors. Profiles that consist of tables, like those for CMYK, are
  still ignored. The thumbnails of all images are created again once.
- Show the names of the buttons in the bar of the previews when the mouse is
  over them.
- Remove the download button from the panel with the details of a package. The
  bar has the same button, so all previews work alike now. For a package it is
  named "download", for other files "open in a new tab", and the bar stays
  visible for packages in the fullscreen mode, where it was hidden after 2
  seconds.

## 0.6.0 - 2026-12-23

- Show the details of rpm, deb and apk (Alpine) packages on click: version,
  license, description, dependencies and more, with a button to download the
  package. The signature is not verified. A click no longer downloads the
  package at once; turn off `preview-pkg.enabled` to get that back.
- Show the Alpine logo as the icon of apk files.
- Scroll the text in a preview with the arrow, page, Home and End keys, and
  leave key combinations such as Ctrl+F, Cmd+F or Alt+Left to the browser
  while a preview is open; Ctrl+F toggled the fullscreen mode.
- Center the selection box between the edge of the row and the icon in the
  details view; it was stuck to the top left corner of the row.
- Update the bundled DOMPurify to 3.5.2 (hardening, no known hole in
  vitrine) and marked to 18.4.4 (Markdown fixes), and the build and test
  tools (eslint, glob, jsdom, postcss).

## 0.5.1 - 2026-12-18

- Keep the real name of a folder or file in a packaged download that also
  holds a link to it: the link no longer takes its place (a folder `sub`
  with a link `link-in -> sub` next to it was packaged as `link-in/`).
- Serve the PDF.js files only below their versioned folder, not also
  without the version, where a cache could keep them across upgrades.
- Update `golang.org/x/crypto` to 0.62.0, `x/image` to 0.49.0, `x/term` to
  0.49.0 and `x/sys` to 0.51.0 (no security fixes for vitrine); 24- and
  32-bit BMP files with a color table now get thumbnails.

## 0.5.0 - 2026-12-10

- Preview PDF files in the overlay with a bundled PDF.js viewer (page
  navigation, zoom, search); turn it off with `preview-pdf.enabled`.
- Open links in a previewed PDF in a new tab, let Esc close the preview from
  inside the viewer, and offer the download when a PDF can't be opened.
- Put the version into the path of the PDF.js files, so a CDN never mixes the
  files of two releases after an upgrade.
- Stop a preview that was closed while it was loading from appearing later.

## 0.4.22 - 2026-12-10

- Name the search and filter inputs and turn off their autocomplete, so
  Chrome no longer reports a form field without an id or name.

## 0.4.21 - 2026-12-10

- Stop serving a hidden file as the index of its folder when the index file
  (e.g. `index.html`) is a symbolic link to it.
- Keep entries hidden by their full path out of a folder listing reached
  through a symbolic link to that folder; their name, time and size were
  listed, though they were not served.
- Build the trailing slash redirect from the clean path, so a request for
  `//host` can no longer redirect a browser to another site.
- Answer 404 instead of a redirect for hidden folders requested without a
  trailing slash, so the status no longer confirms that they exist.

## 0.4.20 - 2026-12-09

- Leave the cache and config directories out of folder listings and search
  when they are inside the shared root; they were already not served, but
  their name, time and size were listed.
- Update the bundled `marked` to 18.4.1 and the build-only `glob` to 15.0.3;
  `npm audit` reports zero vulnerabilities.

## 0.4.19 - 2026-12-08

- Prevent thumbnails created by another user in a shared cache from expiring or
  being evicted while in use by refreshing their timestamp via a local copy.
- Write video, document, and converted image captures to a temporary file first
  so no process reads a partially written file, and clean up leftover temporary
  files from interrupted renders.
- Preserve active search and filter results when `autorefresh` reloads a folder;
  clearing the search or filter returns to the current folder listing.

## 0.4.18 - 2026-12-08

- Share the `thumbs` directory with the cache directory's group so
  `docker run --user www-data` can write thumbnails to a cache volume populated
  by the default user (and vice versa). An older `thumbs` directory is
  automatically widened the next time vitrine starts as its owner; otherwise,
  vitrine logs a warning (`chmod 2775` resolves it).

## 0.4.17 - 2026-12-08

- Reject configurations where `view.hidden` or `view.unmanaged` is not an array
  of strings (or where `view` is not an object) instead of skipping them, which
  previously dropped default hidden rules or exposed directories meant to be
  served as static sites; reloads keep the current configuration active.
- Invalidate active admin sessions when `passhash` changes or admin login is
  disabled.
- Continue searching remaining folders after one branch hits the recursion depth
  limit.
- Discard stale search results, folder listings, and custom headers or footers
  that arrive after the visitor has navigated to another folder or search.

## 0.4.16 - 2026-12-08

- Enforce a 30-second read timeout on HTTP requests, including API request
  bodies.
- Build and run the container on Alpine 3.24, upgrade base packages during the
  runtime build, and pick up the BusyBox security update.
- Build with Go 1.27 and report consistent line and column numbers for invalid
  JSON during config validation.
- Use Node.js 26 in frontend CI and update the frontend lockfile, including
  `glob`, browser compatibility data, and the Undici security update.

## 0.4.15 - 2026-12-03

Frontend dependency minor and patch updates:

- Bundled: DOMPurify 3.5.1 (3.4.18 fixes GHSA-qm7q-q8h9-jg8q, which only
  affects `SAFE_FOR_TEMPLATES`, unused by vitrine) and `marked` 18.4.0 (Markdown
  parsing fixes; some documents may render slightly differently).
- Build and test only: `eslint` 10.16.0, `glob` 15.0.0, `jsdom` 31.0.1,
  `postcss` 8.5.34, `autoprefixer` 10.7.1, `cross-spawn` 7.1.2; `npm audit`
  reports zero vulnerabilities.
- Removed the `minimatch` override now that `eslint` depends on a fixed version.

## 0.4.14 - 2026-11-25

- Open custom headers and footers strictly within the shared root and cap each
  file at 1 MiB; larger files are ignored and logged once.
- Read thumbnail sources from verified file handles and invalidate cache keys
  when a source changes (existing thumbnails are regenerated once after
  upgrading). On Linux and macOS, `ffmpeg` and ImageMagick read the verified
  file directly via its open file descriptor, avoiding extra copies and new size
  limits.
- Run PDF and PostScript thumbnail generation with ImageMagick resource limits.
- Serialize password verification per client and limit concurrent
  verifications across clients.
- Enforce write deadlines on archive downloads, including stalled writes.
- Upgrade Alpine runtime packages during Docker image builds.

## 0.4.13 - 2026-11-21

Dependencies:

- Built with Go 1.26.11, which fixes GO-2026-6859 (an HTTP/1 server crash when
  `MaxBytesReader` races with a header write). vitrine does not use
  `MaxBytesReader` and was unaffected, though the published 0.4.12 image was
  built with Go 1.26.10.
- Updated `golang.org/x/crypto` 0.59.0 (drops the unmaintained `openpgp`
  package, GO-2026-5932, which vitrine never imported), `golang.org/x/image`
  0.48.0, `golang.org/x/term` 0.48.0, and `golang.org/x/sys` 0.50.0.

## 0.4.12 - 2026-11-08

Security fixes:

- Reject configurations containing invalid `view.hidden` regex patterns (such as
  a PCRE lookahead like `^passwd(?!\.local2)`, which RE2 does not support).
  Previously, uncompilable patterns were skipped, leaving matching entries
  listed and servable; vitrine now refuses to start on invalid patterns, and
  reloads keep the previous configuration.
- Show a visible symbolic link's own metadata in directory listings when it
  points to a hidden or excluded target inside the share, rather than exposing
  the target's size, timestamp, and type.

## 0.4.11 - 2026-11-03

Security fixes:

- Prevent Go's MIME sniffing from serving files with unknown extensions (`.md`,
  `.markdown`, extensionless files, etc.) as `text/html` when their content
  resembles HTML, which could execute scripts on vitrine's origin. vitrine now
  assigns the content type itself and serves HTML- or XML-like unknown files as
  `text/plain`; explicit document types (HTML, SVG, XML, and `+xml` types)
  retain `Content-Security-Policy: sandbox`.
- Open files inside archive downloads through the directory tree just like
  single-file downloads: if a file or parent folder is swapped for a symlink
  after the archive is planned, it is no longer followed and the download fails.
- Serve cached thumbnails only while their source files remain servable (not
  deleted, hidden, or inside an unlisted folder); after a restart, thumbnails
  become servable again once requested by a client.
- Invoke `du` without `-L` for `foldersize.type` `shell-du` so reported sizes do
  not follow symbolic links.
- Replace backslashes in archive entry names with `_`.
- Strip `<style>` elements as well as `id` and `name` attributes when sanitizing
  Markdown and custom headers (and strip inline `style` attributes in Markdown).
- Emit a `vitrine validate` warning for unsalted SHA-512 `passhash` values
  (still accepted), and log a single warning when proxy headers arrive without
  `-trusted-proxy` configured (otherwise client IPs and the `Secure` cookie flag
  reflect the proxy rather than the client).
- Frontend tooling: `eslint` 10.14, `marked` 18.1.3. `npm audit` reports 6
  moderate advisories for `minimatch` inside `eslint`'s dependencies (used only
  during linting, not bundled).

## 0.4.10 - 2026-10-28

- Update Go modules `golang.org/x/crypto` 0.58, `x/image` 0.47, `x/term` 0.47,
  and `x/sys` 0.49. `go.mod` continues to specify only the Go minor version
  (`go 1.26.0`), while builds use the latest patch release: CI now requests
  `1.26` instead of the pinned patch version from `go.mod`, picking up the
  `crypto/x509` fix for GO-2026-6809 (Go 1.26.10); Docker builds already used
  the latest `golang:1.26`.
- Update frontend tooling and bundled libraries: `marked` 18.1.2, `jsdom`
  30.1.3, `eslint` 10.13, `eslint-plugin-es-x` 10.1, `postcss` 8.5.32,
  `autoprefixer` 10.6.2, and `glob` 14 (bundled script rebuilt; stylesheet
  unchanged).

## 0.4.9 - 2026-10-27

- Update DOMPurify to 3.4.17 and rebuild the frontend to include upstream
  sanitizer security fixes; update `brace-expansion`, `source-map-js`, and
  `undici` in frontend tooling to address denial-of-service and integrity
  validation advisories.

## 0.4.8 - 2026-10-03

- Add thumbnails (and `preview-img.size` samples) for TIFF, PSD, ICO, JPEG 2000,
  JPEG XL, and TGA images via ImageMagick, alongside AVIF and HEIC; all are
  included in the default `thumbnails.img` list (ICO was previously listed but
  had no decoder).
- Cap ImageMagick conversions: skip sources larger than 256 MiB, enforce memory,
  map, disk, and time limits, flatten transparent areas onto white, and convert
  CMYK to sRGB.
- Recognize additional file types: `.tif`, `.jfif`, `.jpe`, `.apng`, RAW formats
  (`cr3`, `arw`, `dng`, `raf`, `orf`, `rw2`, `pef`, `srw`; no browser preview),
  and the new types `img-jp2`, `img-jxl`, and `img-tga`.

## 0.4.7 - 2026-10-02

- Append `?v=<version>` to frontend asset URLs (stylesheets, scripts, favicons,
  and all static images—both server-rendered and script-loaded) so CDNs that
  cache by URL automatically fetch fresh assets after an upgrade. Assets keep
  `Cache-Control: no-cache` and `ETag` headers; the setup response exposes
  `ASSET_VERSION` for the frontend script.

## 0.4.6 - 2026-10-01

- Restore mouse text selection and copying in previews (Markdown, plain text,
  and source code): the preview overlay previously prevented default actions on
  every pointer press, blocking browser text selection. Mouse events remain
  captured inside the overlay, and all other overlay interactions (image/video
  previews, buttons, background) behave as before.

## 0.4.5 - 2026-09-29

- Add `thumbnails.maxCacheTime` to expire unused thumbnails after a specified
  number of days. The default `0` retains thumbnails until
  `thumbnails.maxCacheSize` is reached (LRU eviction). Expired thumbnails are
  swept at startup and hourly, and changes apply without restarting. Accessing
  a thumbnail refreshes its timestamp (at most once per day).

## 0.4.4 - 2026-09-29

- Include `X-Powered-By: vitrine/<version>` on every HTTP response. The README
  documents how to strip it in nginx (`proxy_hide_header`) and Caddy
  (`header_down -X-Powered-By`).

## 0.4.3 - 2026-09-29

- Add Prometheus-style health endpoints: `/-/healthy` returns `200` while
  vitrine is serving requests, and `/-/ready` returns `200` while the shared
  directory is accessible or `503` otherwise (hanging checks, such as a lost
  network mount, time out with `503` after 2 seconds). Both endpoints are
  public, return no sensitive details, and are omitted from access logs.
- Docker image: configure `HEALTHCHECK` against `/-/healthy`, respecting
  `VITRINE_LISTEN` and `VITRINE_BASE_PATH`.

## 0.4.2 - 2026-09-29

- Docker image: add an entrypoint script that forwards CLI flags and the
  `validate`, `passwd`, `version`, and `help` subcommands to `vitrine` (so
  `docker run vitrine validate` continues to work); other commands run
  unchanged.
- Docker image: add `www-data` (UID/GID `82`) alongside `vitrine` (UID/GID
  `1000`), add `vitrine` to the `www-data` group, make `/cache` writable by
  both via setgid, and allow running as `--user www-data`. The default user
  remains UID `1000`.
- Set the container working directory to `/share`.

## 0.4.1 - 2026-09-29

- Print all commands and flags—along with their `VITRINE_*` environment
  variables and defaults—to stdout via `vitrine -h` / `--help`.

## 0.4.0 - 2026-09-29

- Move the admin page from `/_vitrine/public/` to `/-/admin`; the old URL now
  returns `404`. Only the admin page lives under `/-/`; frontend assets
  (`/_vitrine/public/...`) and thumbnails (`/_vitrine/thumbs/...`) keep their
  existing paths.
- Reserve `-` at the root of the shared directory: any top-level entry named `-`
  is always hidden and never served (`-` inside subdirectories is unaffected).

## 0.3.1 - 2026-09-29

- Frontend build: replace the unmaintained `cssmin` package with esbuild's CSS
  minifier and drop the obsolete LESS `ieCompat` option.
- Update frontend dependencies (DOMPurify 3.4.16, `kjua` 0.10, `lolight` 1.4.1,
  `jsdom` 30, `scar` 2.3.4, `eslint`, `autoprefixer`) and switch pinned versions
  to `^` ranges.

## 0.3.0 - 2026-09-29

Remove h5ai compatibility and other deprecated code:

- Drop `_h5ai.` custom header/footer files and the `^_h5ai` hidden pattern.
- Restrict `download.type` to `tar` or `zip` (removing `php-tar`, `shell-tar`,
  and `shell-zip`).
- Generate thumbnails exclusively with `ffmpeg` and ImageMagick 7 (`magick`),
  removing detection and support for `avconv`, `convert`, and GraphicsMagick
  (`gm`).
- Standardize the API error code spelling to `ERR_ILLEGAL_PARAM`.
- Stop migrating preferences stored in the browser by h5ai.
- Switch thumbnail cache filenames from SHA-1 to SHA-224; files from older
  versions are evicted naturally by cache size limits.

## 0.2.3 - 2026-09-29

- Open shared files and directory index files once after access checks and
  verify they match the checked file. Opens inside the root cannot escape it,
  preventing TOCTOU symlink-swap attacks between validation and file reads.

## 0.2.2 - 2026-09-29

- Add `X-Frame-Options: SAMEORIGIN` and
  `Content-Security-Policy: frame-ancestors 'self'` to every response to
  prevent clickjacking while keeping vitrine's own framed previews working.

## 0.2.1 - 2026-09-29

- Add `vitrine -v` / `--version` to print version, branch, revision, build date,
  platform, Go runtime, and build tags, with gray labels on TTYs (`NO_COLOR`
  disables colors).
- Record build dates in Docker images and accept `REVISION` and `BRANCH` build
  arguments.

## 0.2.0 - 2026-09-29

- Add `vitrine validate [-config dir] [-strict]` to check a config directory for
  JSON syntax (with line and column numbers), unknown options (with
  suggestions), types, allowed values and ranges, hidden regex patterns,
  password hashes, and references to themes, languages, and file types.
- Run and log the same validation checks at startup and on every config reload;
  config load errors also report line and column numbers.
- Add file-type mappings for `README`, `LICENSE`, `AUTHORS`, `INSTALL`, and
  `Makefile`, whose text preview styles were configured but never matched.

## 0.1.10 - 2026-09-29

- Info page: display the Go runtime and platform as separate checks.

## 0.1.9 - 2026-09-29

- Limit thumbnail requests: allow up to 2 in progress per client and 16
  globally (excess requests return `429 ERR_BUSY`), queue at most 32 waiting
  renders, and stop generating for a request after 30 seconds.

## 0.1.8 - 2026-09-29

- Add `-access-log` to log every request with the resolved client IP (after
  trusted proxies), status code, bytes transferred, duration, and user agent,
  marking aborted downloads.
- Add `-log-format json` for structured JSON logging.

## 0.1.7 - 2026-09-29

- Speed up large folder listings in details view: skip rendering off-screen rows
  via `content-visibility` and batch row insertion and sorting. For 5,000
  entries, opening drops from ~3.3 s to ~2.4 s, sorting from ~1.1 s to ~0.6 s,
  and relayouts from ~290 ms to ~75 ms.

## 0.1.6 - 2026-09-29

- Upgrade `marked` from 4.0.10 to 18.0.14 (used for Markdown previews and custom
  headers/footers); headings no longer receive automatic `id` attributes.
- Polyfill `Array/String.prototype.at` and `Object.hasOwn` so the frontend
  continues supporting ES2020 browsers.
- Fail the frontend build if the bundle (including dependencies) uses built-ins
  newer than ES2020 without a polyfill.

## 0.1.5 - 2026-09-29

- Add thumbnails for WebP (natively) as well as AVIF and HEIC (via ImageMagick),
  plus browser previews for WebP and AVIF.
- Docs: add Caddy reverse proxy configuration.

## 0.1.4 - 2026-09-29

- Display large image previews progressively while they load.
- Show an informational message and download link when the browser cannot render
  an image.

## 0.1.3 - 2026-09-29

- Add syntax highlighting for code blocks in Markdown previews.

## 0.1.2 - 2026-09-29

- Center the fallback message for unplayable media.

## 0.1.1 - 2026-09-29

- Display a message and download link for unplayable audio and video files
  instead of an infinite loading spinner.

## 0.1.0 - 2026-09-29

Initial release: a Go rewrite of the h5ai backend serving the h5ai frontend.

- Single binary serving the frontend, shared files (with HTTP Range support),
  and the h5ai-compatible API; Docker image bundled with `ffmpeg` and
  ImageMagick.
- Folder listing, search, custom headers/footers, 35 languages, and info page.
- Native streaming `tar`/`zip` archive downloads honoring h5ai limits.
- Thumbnails for images (EXIF-orientation aware), videos, and PDFs with a
  size-bounded cache; `thumbnails.exif` uses embedded EXIF thumbnails when they
  are large enough and not letterboxed.
- Admin login compatible with h5ai password hashes, plus `vitrine passwd`.
- h5ai-compatible configuration merged over built-in defaults and live-reloaded
  every 2 seconds or on `SIGHUP`.
- `-base-path` to serve under a subpath.
- `-follow-symlinks` to follow symlinks pointing outside the shared directory.
- `-trusted-proxy` for reverse proxies (real client IP and TLS detection).
- Hidden entries are neither listed nor served; shared HTML and SVG files are
  sandboxed.
