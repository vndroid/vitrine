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
settings['preview-txt'] = {enabled: true, maxSize: 100000, styles: {'txt-yaml': 3}};
const {XMLHttpRequest} = win;
win.XMLHttpRequest = class {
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
        setTimeout(() => {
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
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-txt.js');
win.XMLHttpRequest = XMLHttpRequest;
const overlay = dom('#pv-overlay')[0];

const open = async (content, size = content.length, answer = () => ({responseText: content})) => {
    respond = answer;
    requests = [];
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
    const item = {label: 'a.yml', type: 'txt-yaml', absHref: '/a.yml', icon: 'x.svg', size, $view};
    $view[0]._item = item;
    event.pub('view.changed', [item], []);
    global.document = doc; // lolight has no other way to get it
    $view.find('a')[0].click();
    await new Promise(resolve => setTimeout(resolve, 600));
    Reflect.deleteProperty(global, 'document');
    const shown = dom('#pv-content-txt')[0];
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
    const large = line.repeat(Math.ceil(50001 / line.length));
    const small = await open(line);
    const plain = await open(large);
    assert.deepEqual(small, {text: line, colored: true, isPart: false});
    assert.deepEqual(plain, {text: large, colored: false, isPart: false});
});

test('ext.preview-txt shows the beginning of large files', async () => {
    const line = 'eine Zeile für sich\n';
    const all = line.repeat(6000);
    const part = line.repeat(Math.floor(100000 / line.length));
    const partial = () => ({status: 206, range: `bytes 0-99999/${all.length}`, responseText: all.slice(0, 100000)});
    const want = {text: part, colored: false, isPart: true};

    assert.deepEqual(await open(all, all.length, partial), want);
    assert.equal(requests[0].headers.Range, 'bytes=0-99999');
    assert.deepEqual(await open(all, null, partial), want, 'unknown size');

    assert.deepEqual(await open(all), want, 'the range is ignored');
    assert.equal(requests[0].isAborted, true);

    const single = 'x'.repeat(99998);
    const broken = () => ({status: 206, range: 'bytes 0-99999/200000', responseText: single + '\ufffd'});
    assert.equal((await open('', 200000, broken)).text, single, 'without a line break');

    // the file changed since it was listed
    const short = () => ({status: 206, range: 'bytes 0-4/5', responseText: 'short'});
    assert.deepEqual(await open('', 200000, short), {text: 'short', colored: true, isPart: false});
    assert.equal((await open('', 200000, () => ({status: 416, responseText: 'invalid range'}))).text, '');
});
