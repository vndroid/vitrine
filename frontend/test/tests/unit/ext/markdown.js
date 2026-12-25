import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';

const {test, assert} = scar;
const win = global.window;

// the module reads the list when it is loaded
const withHosts = async (name, allowedHosts) => {
    settings.external = {allowedHosts};
    return await import('../../../../src/js/lib/ext/markdown.js?' + name);
};
const usual = await withHosts('usual', null);
const none = await withHosts('none', []);
const some = await withHosts('some', ['img.shields.io', '*.example.com', 'media.org:8443']);
settings.external = {allowedHosts: null};

const show = nodes => {
    const el = win.document.createElement('div');
    el.append(nodes);
    return el;
};
const opened = (module, content) => {
    const el = win.document.createElement('div');
    module.showOpened(el, content);
    return el;
};
const srcs = el => [...el.querySelectorAll('[src]')].map(x => x.getAttribute('src'));

test('ext.markdown loads images of the allowed hosts only', () => {
    const allowed = [
        'https://img.shields.io/a.svg', 'http://img.shields.io/a.svg', '//img.shields.io/a.svg', 'https://IMG.shields.io/a.svg',
        'https://cdn.example.com/a.png', 'https://a.b.example.com/a.png', 'https://media.org:8443/a.png', 'https://img.shields.io:443/a.svg'
    ];
    const refused = [
        'https://example.com/a.png', 'https://shields.io/a.svg', 'https://a.img.shields.io/a.svg', 'https://img.shields.io.evil.com/a.svg',
        'https://img.shields.io@evil.com/a.svg', 'https://evilexample.com/a.png', 'https://evil.com/img.shields.io', 'https://evil.com/?.example.com',
        'https://evil.com/#.example.com', 'https://media.org/a.png', 'https://media.org:8444/a.png', 'https://img.shields.io:8080/a.svg',
        'https://evil.com\\.example.com/a.png', '/\\evil.com/a.png', 'ftp://img.shields.io/a.svg', 'https://img.shields.io./a.svg'
    ];
    const own = ['a.png', '/b/c.png', './d.png', 'data:image/gif;base64,R0lGODlhAQABAAAAACw=', 'http://localhost/e.png'];
    const img = src => show(some.render(`<img src="${src}" alt="name">`));
    for (const src of allowed) {
        const el = img(src);
        assert.deepEqual(srcs(el), [src], src);
        assert.equal(el.querySelector('img').getAttribute('referrerpolicy'), 'no-referrer');
    }
    for (const src of refused) {
        const el = img(src);
        assert.deepEqual(srcs(el), [], src);
        assert.equal(el.querySelector('.foreign').textContent, 'name', src);
    }
    for (const src of own) {
        const el = img(src);
        assert.deepEqual(srcs(el), [src], src);
        assert.equal(el.querySelector('img').hasAttribute('referrerpolicy'), false, 'as before');
    }
    for (const src of [...allowed, ...refused]) {
        assert.deepEqual(srcs(show(none.render(`<img src="${src}">`))), [], 'an empty list: ' + src);
        assert.deepEqual(srcs(show(usual.render(`<img src="${src}">`))), [], 'no list, below the list: ' + src);
    }
});

test('ext.markdown shows a link for a picture that does not load', () => {
    const el = show(some.render('![badge](https://img.shields.io/a.svg) [![two](https://img.shields.io/b.svg)](https://ci.org/) ![own](c.png)'));
    el.querySelectorAll('img').forEach(img => img.dispatchEvent(new win.Event('error')));
    assert.deepEqual([...el.querySelectorAll('a')].map(a => a.textContent + ' ' + a.href), [
        'badge https://img.shields.io/a.svg', 'two https://ci.org/'
    ]);
    assert.deepEqual(srcs(el), ['c.png'], 'own pictures stay');
});

test('ext.markdown shows audio and video files of the allowed hosts', () => {
    const el = show(some.render([
        '<video src="https://cdn.example.com/a.mp4" autoplay loop poster="https://evil.com/p.png"></video>',
        '<video><source src="https://evil.com/b.mp4"><source src="https://cdn.example.com/b.webm"><track src="https://evil.com/t.vtt"></video>',
        '<audio src="https://evil.com/c.mp3"></audio>',
        '<audio src="own.mp3" preload="auto"></audio>',
        '<video></video>',
        '<picture><source srcset="https://evil.com/d.webp" src="https://evil.com/d.png"><img src="d.png"></picture>',
        '<source src="https://evil.com/e.png">'
    ].join('\n\n')));
    assert.deepEqual(srcs(el), ['https://cdn.example.com/a.mp4', 'https://cdn.example.com/b.webm', 'own.mp3', 'd.png']);
    assert.equal(el.querySelectorAll('[srcset], [poster], track, picture').length, 0);
    for (const player of el.querySelectorAll('audio, video')) {
        assert.equal(player.getAttribute('preload'), 'none', 'nothing is loaded before a click');
        assert.ok(player.hasAttribute('controls') && !player.hasAttribute('autoplay'));
    }
    assert.equal(el.querySelector('a.foreign').textContent, 'c.mp3');
});

test('ext.markdown keeps opened files as they are without a list', () => {
    const text = [
        '![far](https://evil.com/a.png)', '<div class="hidden">x</div>',
        '<img src="https://evil.com/b.png">'
    ].join('\n\n');
    const el = opened(usual, text);
    assert.deepEqual(srcs(el), ['https://evil.com/a.png', 'https://evil.com/b.png']);
    for (const module of [none, some]) {
        const limited = opened(module, text);
        assert.deepEqual(srcs(limited), []);
        assert.equal(limited.querySelectorAll('.foreign').length, 2);
    }
});

test('ext.markdown never allows scripts, styles and frames', () => {
    const el = opened(some, [
        '<script src="https://cdn.example.com/a.js"></script>', '<link rel="stylesheet" href="https://cdn.example.com/a.css">',
        '<style>@import "https://cdn.example.com/b.css"</style>', '<iframe src="https://cdn.example.com/"></iframe>',
        '<object data="https://cdn.example.com/c.svg"></object>', '<embed src="https://cdn.example.com/d.svg">',
        '<svg><image href="https://cdn.example.com/e.png"/></svg>', '<p style="background:url(https://cdn.example.com/f.png)">text</p>',
        '<img src="https://cdn.example.com/g.png" onerror="alert(1)" srcset="https://evil.com/h.png 2x">'
    ].join('\n\n'));
    assert.equal(el.querySelectorAll('script, link, style, iframe, object, embed, svg, [style], [onerror], [srcset]').length, 0);
    assert.deepEqual(srcs(el), ['https://cdn.example.com/g.png']);
});
