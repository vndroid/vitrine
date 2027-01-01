import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import settings from '../../../../src/js/lib/core/settings.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
let respond = null; // answers a request: {content, status, range, progress}
let requests = [];

// the module reads its settings and the request class when it is loaded
settings['preview-txt'] = {enabled: true, maxSize: 100000, styles: {'txt-ts': 3, 'txt-yaml': 3}};
const {XMLHttpRequest} = win;
// what the server and the worker still have to answer
let pending = 0;
const later = fn => {
    pending += 1;
    setTimeout(() => {
        pending -= 1;
        fn();
    }, 1);
};

const FakeRequest = class {
    static DONE = 4;
    open() {
        this.readyState = 1;
        this.headers = {};
        requests.push(this);
    }
    setRequestHeader(name, value) {
        this.headers[name] = value;
    }
    getResponseHeader() {
        return this.range;
    }
    abort() {
        this.isAborted = true;
    }
    send() {
        later(() => {
            Object.assign(this, {status: 200}, respond(this.headers.Range));
            if (this.onprogress) {
                this.onprogress({loaded: this.responseText.length});
            }
            if (!this.isAborted) {
                this.readyState = 4;
                this.onreadystatechange();
            }
        }, 1);
    }
};

// js/highlight.js in the same thread
const scope = {onmessage: globalThis.onmessage, postMessage: globalThis.postMessage};
await import('../../../../src/js/highlight.js');
const color = globalThis.onmessage;
const workers = [];
const last = () => workers[workers.length - 1];
let isBroken = false;
win.Worker = class {
    constructor(href) {
        workers.push(this);
        this.href = href;
    }
    postMessage(data) {
        later(() => {
            if (isBroken) {
                this.onerror();
                return;
            }
            globalThis.postMessage = answer => this.isTerminated || this.onmessage({data: answer});
            color({data});
        }, 1);
    }
    terminate() {
        this.isTerminated = true;
    }
};
Object.assign(globalThis, scope);
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-txt.js');
const overlay = dom('#pv-overlay')[0];

const open = async (content, size = content.length, answer = () => ({responseText: content}), label = 'a.yml') => {
    respond = answer;
    requests = [];
    win.XMLHttpRequest = FakeRequest;
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
    const item = {label, type: 'txt-yaml', absHref: '/a.yml', icon: 'x.svg', size, $view};
    $view[0]._item = item;
    event.pub('view.changed', [item], []);
    $view.find('a')[0].click();
    // at least 30 ms, and on a slow machine until everything is answered
    for (let quiet = 0; quiet < 3; quiet = pending ? 0 : quiet + 1) {
        await new Promise(resolve => setTimeout(resolve, 10));
    }
    win.XMLHttpRequest = XMLHttpRequest;
    const shown = dom('#pv-content-txt')[0];
    if (!shown) {
        const message = dom('#pv-content-unsupported p').attr('class');
        preview.exit();
        return message;
    }
    const part = shown.querySelector('.txt-part');
    if (part) {
        part.remove();
    }
    const res = {text: shown.textContent, colored: shown.querySelectorAll('span').length > 0, isPart: !!part};
    preview.exit();
    return res;
};

test('ext.preview-txt colors only files up to a limit', async () => {
    const line = 'name: "value" # comment\n';
    const large = line.repeat(Math.ceil(200001 / line.length));
    assert.equal(workers.length, 0, 'not loaded before it is needed');
    assert.deepEqual(await open(large, 1), {text: large, colored: false, isPart: false});
    assert.equal(workers.length, 0);
    assert.deepEqual(await open(line), {text: line, colored: true, isPart: false});
    assert.ok(last().href.includes('js/highlight.js'), last().href);
});

test('ext.preview-txt colors by the name of the file', async () => {
    const colors = async (text, label) => {
        let html = '';
        const answer = () => ({responseText: text});
        const worker = last();
        const {onmessage} = worker;
        worker.onmessage = ev => {
            html = ev.data.html || html;
            onmessage(ev);
        };
        assert.equal((await open(text, 10, answer, label)).text, text, label);
        worker.onmessage = onmessage;
        return [...html.matchAll(/<span class="hljs-(comment|string|keyword)">(.*?)<\/span>/g)].map(m => m[1] + ' ' + m[2]);
    };
    assert.deepEqual(await colors("-- don't\nSELECT 'it''s';", 'a.sql'), ['comment -- don&#x27;t', 'keyword SELECT', 'string &#x27;it&#x27;&#x27;s&#x27;']);
    assert.deepEqual(await colors("-- it's\nlocal a", 'A.LUA'), ['comment -- it&#x27;s', 'keyword local']);
    assert.deepEqual(await colors('RUN x', 'Dockerfile'), ['keyword RUN']);
    assert.deepEqual(await colors('# <b>x</b>', 'dockerfile.dev'), ['comment # &lt;b&gt;x&lt;/b&gt;']);
    assert.deepEqual(await colors('rem it\'s\necho a', 'a.bat'), ['comment rem it&#x27;s']);
    assert.deepEqual(await colors('f <- "a" # b', 'a.R'), ['string &quot;a&quot;', 'comment # b']);
    assert.deepEqual(await colors('return @"a"; // b', 'a.m'), ['keyword return', 'string @&quot;a&quot;', 'comment // b']);
    assert.deepEqual(await colors('node { } // b', 'Jenkinsfile'), ['comment // b']);
    assert.deepEqual(await colors('{"a": "b"}\n{"a": "c"}', 'a.jsonl'), ['string &quot;b&quot;', 'string &quot;c&quot;']);
    assert.deepEqual(await colors('<A><!-- b --></A>', 'a.csproj'), ['comment &lt;!-- b --&gt;']);
    assert.deepEqual(await colors('const a = 1; // b', 'a.mts'), ['keyword const', 'comment // b']);
    assert.deepEqual(await colors('<?xml version="1.0"?><!-- b --><TS/>', 'de.ts'), ['string &quot;1.0&quot;', 'comment &lt;!-- b --&gt;'], 'Qt');
    assert.deepEqual(await colors('const a', 'a.zig'), [], 'not known');
    assert.deepEqual(await colors('const a', 'a.constructor'), []);
});

test('ext.preview-txt stops a worker that takes too long', async () => {
    const text = 'a: "b"\n';
    const {setTimeout: timeout} = win;
    const {postMessage} = win.Worker.prototype;
    const before = workers.length;
    win.setTimeout = (fn, ms) => Reflect.apply(timeout, win, [fn, ms === 3000 ? 5 : ms]);
    win.Worker.prototype.postMessage = function hang({id}) {
        setTimeout(() => this.onmessage({data: {id, isStarted: true}}), 1);
    };
    assert.deepEqual(await open(text), {text, colored: false, isPart: false});
    assert.equal(last().isTerminated, true);
    Object.assign(win.Worker.prototype, {postMessage});
    win.setTimeout = timeout;

    assert.equal((await open(text)).colored, true, 'the next one works');
    assert.equal(workers.length, before + 1);

    isBroken = true;
    assert.deepEqual(await open(text), {text, colored: false, isPart: false}, 'the script is missing');
    isBroken = false;
    assert.equal((await open(text)).colored, true);
});

test('ext.preview-txt shows the beginning of large files', async () => {
    const line = 'Zeile: "für sich"\n';
    const all = line.repeat(6000);
    const part = line.repeat(Math.floor(100000 / line.length));
    const partial = () => ({status: 206, range: `bytes 0-99999/${all.length}`, responseText: all.slice(0, 100000)});
    const want = {text: part, colored: true, isPart: true};

    assert.deepEqual(await open(all, all.length, partial), want);
    assert.equal(requests[0].headers.Range, 'bytes=0-99999');
    assert.deepEqual(await open(all, null, partial), want, 'unknown size');

    assert.deepEqual(await open(all), want, 'the range is ignored');
    assert.equal(requests[0].isAborted, true);

    const single = 'x'.repeat(99998);
    const broken = () => ({status: 206, range: 'bytes 0-99999/200000', responseText: single + '\ufffd'});
    assert.equal((await open('', 200000, broken)).text, single, 'without a line break');

    // the file changed since it was listed
    const short = () => ({status: 206, range: 'bytes 0-7/8', responseText: 'short: 1'});
    assert.deepEqual(await open('', 200000, short), {text: 'short: 1', colored: true, isPart: false});
    assert.equal((await open('', 200000, () => ({status: 416, responseText: 'invalid range'}))).text, '');
});

test('ext.preview-txt tells when a file could not be loaded', async () => {
    const failed = 'l10n-fileFailed';
    assert.equal(await open('', 1, () => ({status: 404, responseText: '404 page not found\n'})), failed, 'deleted');
    assert.equal(await open('', 1, () => ({status: 0, responseText: ''})), failed, 'no connection');
    assert.equal(await open('', 200000, () => ({status: 502, responseText: '<h1>Bad Gateway</h1>'})), failed);
    const long = '<p>Not available</p>\n'.repeat(6000); // more than the limit
    for (const status of [404, 403, 502]) {
        assert.equal(await open('', 200000, () => ({status, responseText: long})), failed, `${status} with a long page`);
    }
    assert.equal((await open('', 200000, () => ({status: 416, responseText: long}))).text, '', 'the file is empty now');
    assert.deepEqual(await open('', 0), {text: '', colored: false, isPart: false}, 'an empty file');
});

test('ext.preview-txt shows the text of Markdown that can\'t be rendered', async () => {
    const {styles} = settings['preview-txt'];
    const crafted = '>'.repeat(60000) + ' x';
    styles['txt-yaml'] = 2;
    assert.equal((await open('*Hello*', 7)).text.trim(), 'Hello');
    assert.deepEqual(await open(crafted), {text: crafted, colored: false, isPart: false});
    styles['txt-yaml'] = 3;
});
