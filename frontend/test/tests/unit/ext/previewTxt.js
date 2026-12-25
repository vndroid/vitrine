import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import settings from '../../../../src/js/lib/core/settings.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
let answer = '';

// the module reads its settings and the request class when it is loaded
settings['preview-txt'] = {enabled: true, styles: {'txt-yaml': 3}};
const {XMLHttpRequest} = win;
win.XMLHttpRequest = class {
    static DONE = 4;
    open() {
        this.readyState = 1;
    }
    send() {
        setTimeout(() => {
            this.readyState = 4;
            this.responseText = answer;
            this.onreadystatechange();
        }, 1);
    }
};
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-txt.js');
win.XMLHttpRequest = XMLHttpRequest;
const overlay = dom('#pv-overlay')[0];

const open = async content => {
    answer = content;
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
    const item = {label: 'a.yml', type: 'txt-yaml', absHref: '/a.yml', icon: 'x.svg', size: content.length, $view};
    $view[0]._item = item;
    event.pub('view.changed', [item], []);
    $view.find('a')[0].click();
    await new Promise(resolve => setTimeout(resolve, 600));
    const shown = dom('#pv-content-txt')[0];
    const res = {text: shown.textContent, colored: shown.querySelectorAll('span').length > 0};
    preview.exit();
    return res;
};

test('ext.preview-txt colors only files up to a limit', async () => {
    const line = 'name: "value" # comment\n';
    const large = line.repeat(Math.ceil(50001 / line.length));
    global.document = doc; // lolight has no other way to get it
    const small = await open(line);
    const plain = await open(large);
    Reflect.deleteProperty(global, 'document');
    assert.deepEqual(small, {text: line, colored: true});
    assert.deepEqual(plain, {text: large, colored: false});
});
