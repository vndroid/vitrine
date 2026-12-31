import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;

settings.readme = {enabled: true, maxSize: 1000};
const {default: base} = await import('../../../../src/js/lib/view/base.js');
await import('../../../../src/js/lib/ext/readme.js');

const el = base.$content[0].querySelector('#content-readme');
const text = el.querySelector('.markdown');
const isShown = () => !el.classList.contains('hidden');
const wait = (ms = 10) => new Promise(resolve => setTimeout(resolve, ms));
const file = (label, time = 1, size = 10) => ({label, time, size, absHref: '/docs/' + label, isFolder: () => false, isCurrentParentFolder: () => false});
const folder = (...items) => ({content: Object.fromEntries(items.map(item => [item.absHref, item]))});

// Runs a test with a server that has one text for every address.
const withText = async (answers, fn) => {
    const {XMLHttpRequest} = win;
    const hrefs = [];
    win.XMLHttpRequest = class {
        static DONE = 4;
        open(method, href) {
            hrefs.push(href);
            this.href = href;
        }
        setRequestHeader(name, value) {
            this.range = value;
        }
        getResponseHeader() {
            return 'bytes 0-999/5000';
        }
        send() {
            const {content, status = this.range ? 206 : 200, delay = 1} = answers[this.href];
            setTimeout(() => {
                Object.assign(this, {readyState: 4, status, responseText: content});
                this.onreadystatechange();
            }, delay);
        }
    };
    doc.body.replaceChildren(base.$mainrow[0]);
    try {
        await fn(hrefs);
    } finally {
        event.pub('view.location.shown', folder());
        win.XMLHttpRequest = XMLHttpRequest;
    }
};

test('ext.readme shows only a file with the exact name', () => withText({'/docs/README.md': {content: '# Hello'}}, async hrefs => {
    for (const name of ['readme.md', 'Readme.md', 'README.MD', 'README', 'README.txt', 'README.markdown', 'README.md.bak', 'xREADME.md']) {
        event.pub('view.location.shown', folder(file(name)));
        await wait();
        assert.equal(isShown(), false, name);
    }
    event.pub('view.location.shown', folder({...file('README.md'), isFolder: () => true}));
    event.pub('view.location.shown', folder(file('README.md', 1, 0)));
    await wait();
    assert.equal(hrefs.length, 0, 'nothing is loaded for a folder, an empty file or another name');

    event.pub('view.location.shown', folder(file('readme.md'), file('README.md')));
    await wait();
    assert.equal(isShown() && text.querySelector('h1').textContent, 'Hello');
    assert.equal(el.querySelector('#readme-name').textContent.trim(), 'README.md');
    assert.ok(el.querySelector('.readme-part').classList.contains('hidden'), 'it is complete');
}));

test('ext.readme follows the view', () => withText({'/docs/README.md': {content: 'one'}}, async hrefs => {
    const docs = folder(file('README.md', 2));
    event.pub('view.location.shown', docs);
    await wait();
    event.pub('view.location.hidden');
    assert.equal(isShown(), false, 'search results');
    event.pub('location.refreshed', docs, [], []);
    assert.equal(isShown(), false, 'a refresh does not bring it back');
    event.pub('view.location.shown', docs);
    assert.ok(isShown());
    event.pub('location.refreshed', docs, [], []);
    await wait();
    assert.equal(hrefs.length, 1, 'the same version is loaded once');
    event.pub('location.refreshed', folder(file('README.md', 3)), [], []);
    await wait();
    assert.equal(hrefs.length, 2, 'a new version');
    event.pub('location.refreshed', folder(), [], []);
    assert.equal(isShown(), false, 'the file is gone');
}));

test('ext.readme drops late and failed answers', () => withText({
    '/docs/README.md': {content: 'late', delay: 20},
    '/other/README.md': {content: 'other'},
    '/lost/README.md': {content: '404 page not found', status: 404}
}, async () => {
    const at = href => folder({...file('README.md', 4), absHref: href});
    event.pub('view.location.shown', at('/docs/README.md'));
    event.pub('view.location.shown', at('/other/README.md'));
    await wait(40);
    assert.equal(isShown() && text.textContent.trim(), 'other');
    event.pub('view.location.shown', at('/lost/README.md'));
    await wait();
    assert.equal(isShown(), false, 'no error page');
    event.pub('view.location.shown', at('/docs/README.md'));
    event.pub('view.location.shown', folder());
    await wait(40);
    assert.equal(isShown(), false, 'the folder was left');
}));

test('ext.readme shows the beginning of a large file', () => withText({'/docs/README.md': {content: 'line\nhalf a li'}}, async () => {
    event.pub('view.location.shown', folder(file('README.md', 5, 5000)));
    await wait();
    assert.equal(text.textContent.trim(), 'line');
    assert.equal(el.querySelector('.readme-part').classList.contains('hidden'), false);
}));

test('ext.readme loads nothing from other servers', () => withText({'/docs/README.md': {content: [
    '![own](a.png) ![far](https://example.com/b.png) [![badge](https://example.com/c.svg)](https://example.com/ci)',
    '![](https://example.com/d%20e.png) ![bad](https://%zz/) <img src="//example.com/e.png" srcset="https://example.com/f.png 2x" alt="two">',
    '<picture><source srcset="https://example.com/g.png"><img src="own.png"></picture><video src="https://example.com/h.mp4"></video>',
    '<table background="https://example.com/i.png" class="hidden" style="color:red" id="view"><tr><td>cell</td></tr></table>',
    '<form action="https://example.com/"><input type="password"><button>go</button></form><svg><image href="https://example.com/j.png"/></svg>'
].join('\n\n')}}, async () => {
    event.pub('view.location.shown', folder(file('README.md', 6)));
    await wait();
    assert.deepEqual([...text.querySelectorAll('img')].map(img => img.getAttribute('src')), ['a.png', 'own.png']);
    assert.deepEqual([...text.querySelectorAll('a')].map(a => a.textContent + ' ' + a.href), [
        'far https://example.com/b.png', 'badge https://example.com/ci', 'd e.png https://example.com/d%20e.png',
        'two http://example.com/e.png', 'h.mp4 https://example.com/h.mp4'
    ], 'links instead, none in a link');
    assert.equal(text.querySelectorAll('form, input, button, video, source, picture, svg, [srcset], [background], [style], [id]').length, 0);
    assert.equal(text.querySelectorAll('.hidden').length, 0, 'no classes of the page');
    assert.equal(text.querySelector('.table td').textContent, 'cell');
}));

test('ext.readme links to headings', () => withText({'/docs/README.md': {content: [
    '[a](#how-to-use-it) [b](#配置) [c](#same-1) [d](#nothing) [e](#%zz)', '## How to: use it?', '## 配置', '## Same', '### Same'
].join('\n\n')}}, async () => {
    event.pub('view.location.shown', folder(file('README.md', 7)));
    await wait();
    const {scrollIntoView} = win.Element.prototype;
    const found = [];
    win.Element.prototype.scrollIntoView = function scroll() {
        found.push(this.localName + ' ' + this.textContent);
    };
    try {
        text.querySelectorAll('a').forEach(a => a.click());
    } finally {
        win.Element.prototype.scrollIntoView = scrollIntoView;
    }
    assert.deepEqual(found, ['h2 How to: use it?', 'h2 配置', 'h3 Same']);
    assert.equal(win.location.hash, '');
}));

test('ext.readme leaves out a crafted file', () => withText({'/docs/README.md': {content: 'fine'}, '/crafted/README.md': {content: '>'.repeat(60000) + ' x'}}, async hrefs => {
    event.pub('view.location.shown', folder(file('README.md')));
    await wait();
    assert.ok(isShown());
    const crafted = folder({...file('README.md'), absHref: '/crafted/README.md'});
    event.pub('view.location.shown', crafted);
    await wait(200);
    assert.equal(isShown(), false);
    event.pub('location.refreshed', crafted);
    await wait();
    assert.deepEqual([isShown(), hrefs.length], [false, 2], 'not tried again with every refresh');
    event.pub('view.location.shown', folder(file('README.md')));
    await wait();
    assert.ok(isShown());
}));
