import fs from 'node:fs/promises';
import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import event from '../../../../src/js/lib/core/event.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;

// the modules read the configuration when they are loaded
Object.assign(config, {
    setup: {PUBLIC_HREF: '/_vitrine/public/', ASSET_VERSION: 'test', IMAGES_VERSION: 'images', ROOT_HREF: '/'},
    options: {checksum: {enabled: true}, 'preview-ar': {enabled: true}, 'preview-pkg': {enabled: true}},
    types: {},
    theme: {},
    langs: {en: 'english'}
});
await import('../../../../src/js/lib/ext/l10n.js');
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-pkg.js');
preview.register(['img-png'], async () => dom('<img/>'));
preview.register(['x-broken'], async () => {
    throw new Error('a mistake in a viewer');
});
const overlay = doc.getElementById('pv-overlay');

const info = {
    format: 'deb',
    name: 'hello',
    version: '1.0-1',
    arch: 'amd64',
    summary: 'example package',
    description: 'The description.',
    url: 'https://example.org/',
    built: 1765432100,
    installedSize: 4096,
    relations: [
        {name: 'PreDepends', items: ['dpkg'], total: 1},
        {name: 'Depends', items: Array(13).fill('lib'), total: 4213}
    ]
};
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const text = selector => dom(selector).text();

// Shows a list with the packages and opens the first one; answer(href)
// returns what the server sends.
const open = async (names, answer, type = 'ar-deb') => {
    const requests = [];
    server.request = async ({pkg}) => {
        requests.push(pkg);
        return answer(pkg, requests.length);
    };
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const items = names.map(label => {
        const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
        const item = {label, type, absHref: '/' + label, size: 1000, icon: 'x.svg', $view};
        $view[0]._item = item;
        return item;
    });
    event.pub('view.changed', items, []);
    const link = items[0].$view.find('a')[0];
    link.focus();
    link.click();
    await wait(5);
    return {requests, link};
};

const press = (el, keyCode, opts) => {
    const ev = new win.KeyboardEvent('keydown', {keyCode, bubbles: true, cancelable: true, ...opts});
    el.dispatchEvent(ev);
    return ev;
};

test('ext.preview-pkg shows the metadata', async () => {
    await open(['hello.deb'], () => ({pkg: info}));
    assert.equal(text('#pv-content-pkg .pkg-name'), 'hello');
    assert.equal(text('#pv-content-pkg .pkg-version'), '1.0-1');
    assert.deepEqual(dom('.pkg-badges span').map(el => el.textContent), ['DEB', 'amd64']);
    assert.equal(text('.pkg-summary'), 'example package');
    assert.equal(text('.pkg-description'), 'The description.');
    assert.deepEqual(dom('.pkg-fields dt').map(el => el.textContent),
        ['Homepage', 'Built', 'Package size', 'Installed size'], 'only what the package has, with labels');
    assert.deepEqual(dom('.pkg-rel').map(el => el.textContent), ['Pre-Depends', 'Depends']);
    assert.deepEqual(dom('.pkg-count').map(el => el.textContent), ['1', '13 / 4213']);
    assert.deepEqual(dom('#pv-content-pkg details').map(el => el.open), [false, false], 'the lists start closed');
    preview.exit();
});

test('ext.preview-pkg names the format', async () => {
    const formats = {rpm: 'RPM', deb: 'DEB', apk: 'APK v2', apk3: 'APK v3', ipk: 'IPK', pacman: 'PKG'};
    for (const format of Object.keys(formats)) {
        await open(['hello'], () => ({pkg: {...info, format}}));
        assert.deepEqual(dom('.pkg-badges span').map(el => el.textContent), [formats[format], 'amd64']);
        preview.exit();
    }
});

test('ext.preview shows what the buttons of the bar do', async () => {
    const link = () => ['href', 'target', 'download'].map(key => dom('#pv-bar-raw a').attr(key));
    const tips = () => dom('#pv-buttons .bar-tip').map(el => el.textContent);

    await open(['hello.deb'], () => ({pkg: info}));
    assert.deepEqual(link(), ['/hello.deb', null, 'hello.deb'], 'the browser can\'t show a package');
    assert.deepEqual(tips(), ['close', 'download', 'calculate the SHA-256', 'photo details', 'full screen', 'next', 'previous']);
    preview.exit();

    await open(['photo.png'], () => ({}), 'img-png');
    assert.deepEqual(link(), ['/photo.png', '_blank', null]);
    assert.deepEqual(tips(), ['close', 'open in a new tab', 'calculate the SHA-256', 'photo details', 'full screen', 'next', 'previous']);
    preview.exit();

    await open(['hello.deb'], () => ({pkg: info}));
    assert.deepEqual(link(), ['/hello.deb', null, 'hello.deb'], 'also after an image');
    preview.exit();
});

test('ext.preview keeps the bar for a package in the fullscreen mode', async () => {
    const isShown = () => !dom('#pv-bottombar').isHidden();

    // the content of the first one comes when the bar is already hidden
    await open(['a.deb', 'b.deb'], () => wait(2300).then(() => ({pkg: info})));
    press(doc.body, 70);
    await wait(2100);
    assert.equal(isShown(), false, 'hidden after 2 seconds, like for an image');
    await wait(400);
    assert.equal(text('.pkg-name'), 'hello');
    assert.equal(isShown(), true, 'back with the package');
    await wait(2100);
    assert.equal(isShown(), true, 'and it stays');
    press(doc.body, 70);
    preview.exit();
});

test('ext.preview-pkg shows untrusted values as text only', async () => {
    const evil = '<img src=x onerror=alert(1)><a href="https://example.org">x</a>';
    const script = ['javascript', 'alert(1)'].join(':');
    const pkg = {format: 'deb', relations: [{name: 'Depends', items: [evil], total: 1}], url: script};
    ['name', 'version', 'arch', 'summary', 'description', 'license', 'maintainer', 'vendor', 'section',
        'priority', 'source', 'compression'].forEach(key => {
        pkg[key] = evil + key;
    });
    await open(['evil.deb'], () => ({pkg}));
    const $panel = dom('#pv-content-pkg');
    assert.equal($panel.length, 1);
    assert.equal($panel.find('img').length, 1, 'only the icon');
    assert.equal($panel.find('a').length, 0, 'no link');
    assert.equal($panel.find('.pkg-name').text(), evil + 'name');
    assert.equal($panel.find('li').text(), evil);
    assert.equal(dom('.pkg-fields dd').map(el => el.textContent).includes(script), true, 'the address is there as text');
    preview.exit();

    await open(['good.deb'], () => ({pkg: info}));
    const link = dom('.pkg-fields a')[0];
    assert.equal(link.getAttribute('href'), 'https://example.org/');
    assert.equal(link.target, '_blank');
    assert.equal(link.rel, 'noopener noreferrer');
    preview.exit();
});

test('ext.preview-pkg offers the download of other files', async () => {
    const messages = {
        ERR_PKG_ANDROID: 'This is an Android app, not a Linux package.',
        ERR_PKG_VERSION: 'This version of the apk format is not supported.',
        ERR_UNSUPPORTED: 'This package can\'t be read.',
        ERR_DISABLED: 'This package can\'t be read.'
    };
    for (const err of Object.keys(messages)) {
        await open(['app.apk'], () => ({err, msg: '<b>message</b>'}));
        assert.equal(text('#pv-content-unsupported p'), messages[err]);
        assert.equal(dom('#pv-content-unsupported a').attr('href'), '/app.apk');
        assert.equal(text('#pv-content-unsupported a'), 'download');
        preview.exit();
    }
    for (const answer of [null, {err: new SyntaxError('no JSON'), txt: '<h1>Bad Gateway</h1>'}]) {
        await open(['a.apk'], () => answer, 'ar-apk');
        assert.equal(text('#pv-content-unsupported p'), 'This file could not be loaded.', 'nobody knows whether it can be read');
        preview.exit();
    }
});

test('ext.preview does not wait for a viewer that failed', async () => {
    await open(['a.x'], null, 'x-broken');
    assert.equal(text('#pv-content-unsupported p'), 'The browser can\'t open this file.');
    assert.ok(dom('#pv-spinner').isHidden());
    preview.exit();
});

test('ext.preview-pkg asks a busy server again', async () => {
    const {requests} = await open(['a.deb', 'b.deb'], (href, count) => count < 3 ? {err: 'ERR_BUSY'} : {pkg: {...info, name: href}});
    assert.equal(dom('#pv-container').children().length, 0, 'no message in the meantime');
    await wait(850);
    assert.deepEqual(requests, ['/a.deb', '/a.deb', '/a.deb']);
    assert.equal(text('.pkg-name'), '/a.deb');
    preview.exit();

    const other = await open(['a.deb', 'b.deb'], href => href === '/a.deb' ? {err: 'ERR_BUSY'} : {pkg: {...info, name: href}});
    press(doc.body, 39);
    await wait(850);
    assert.deepEqual(other.requests, ['/a.deb', '/b.deb'], 'not for a package that was left');
    assert.equal(text('.pkg-name'), '/b.deb');
    preview.exit();
});

test('ext.preview keeps the keys of a text', async () => {
    const {link} = await open(['a.deb', 'b.deb'], href => ({pkg: {...info, name: href}}));
    const panel = doc.getElementById('pv-content-pkg');
    const current = () => preview.item.label;
    assert.equal(doc.activeElement, panel, 'the panel has the focus, so keys scroll it');

    assert.equal(press(panel, 40).defaultPrevented, false, 'down scrolls');
    assert.equal(press(panel, 9, {key: 'Tab'}).defaultPrevented, false, 'tab moves the focus');
    assert.equal(press(dom('#pv-bar-raw a')[0], 9, {key: 'Tab'}).defaultPrevented, false, 'also out of the toolbar');
    assert.equal(press(panel, 67, {metaKey: true}).defaultPrevented, false, 'cmd+c copies');
    assert.equal(press(panel, 70, {ctrlKey: true}).defaultPrevented, false, 'ctrl+f finds');
    assert.equal(press(panel, 37, {altKey: true}).defaultPrevented, false, 'alt+left goes back');
    assert.equal(press(dom('.pkg-fields a')[0], 13).defaultPrevented, false, 'enter opens a link');
    assert.equal(press(dom('summary')[0], 13).defaultPrevented, false, 'enter opens a list');
    assert.equal(press(dom('summary')[0], 32).defaultPrevented, false, 'space opens a list');
    const button = dom('#pv-bar-raw a')[0];
    assert.equal(press(button, 70, {ctrlKey: true}).defaultPrevented, false, 'ctrl+f finds, also from the toolbar');
    assert.equal(press(button, 13).defaultPrevented, false, 'enter opens the link of the toolbar');
    assert.equal(current(), 'a.deb', 'none of them shows another file');

    assert.equal(press(panel, 39).defaultPrevented, true);
    assert.equal(current(), 'b.deb', 'right shows the next file');
    await wait(5);
    assert.equal(doc.activeElement.id, 'pv-content-pkg', 'the new panel has the focus');
    press(doc.activeElement, 32);
    assert.equal(current(), 'a.deb', 'space shows the next file');
    press(doc.body, 37);
    assert.equal(current(), 'b.deb', 'left shows the previous file');
    press(doc.body, 27);
    assert.equal(preview.item, null, 'esc closes the preview');
    assert.equal(doc.activeElement, link, 'the focus is back in the list');
});

test('ext.l10n translates elements by class', async () => {
    const $el = dom('<div><p class="x l10n-pkgNote">a</p><input class="l10n_ph-search" value="b"/><i class="l10n-none">c</i><b class="l10n_al-close">d</b><img class="l10n_alt-folder" alt="e"/></div>');
    event.pub('l10n.refresh', $el);
    assert.equal($el.find('p').text(), 'Read from the package itself, the signature is not verified.');
    assert.equal($el.find('input').attr('placeholder'), 'search');
    assert.equal($el.find('i').text(), 'c', 'an unknown key keeps the text');
    assert.equal($el.find('b').attr('aria-label') + $el.find('b').text(), 'closed');
    assert.equal($el.find('img').attr('alt'), 'folder');

    // en.json is the reference for translators, the values are in l10n.js
    const file = new global.URL('../../../../../web/conf/l10n/en.json', import.meta.url);
    const en = JSON.parse((await fs.readFile(file, 'utf8')).replace(/\/\*.*?\*\//s, ''));
    Object.keys(en).forEach(key => {
        const $span = dom(`<div><span class="l10n-${key}"></span></div>`);
        event.pub('l10n.refresh', $span);
        assert.equal($span.text(), en[key], key);
    });
});
