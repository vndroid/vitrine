import lolight from 'lolight';
import {marked} from 'marked';
import util from '../../util/index.js';
import event from '../../core/event.js';
import allsettings from '../../core/settings.js';
import preview from './preview.js';
const {keys, dom, sanitizeHtml} = util;


const win = global.window;
const XHR = win.XMLHttpRequest;
const settings = Object.assign({
    enabled: false,
    maxSize: 1048576,
    styles: {}
}, allsettings['preview-txt']);
// larger files and code blocks are shown without highlighting: its time grows
// with the square of the length, 200 KB would block the page for 13 seconds
const maxHighlightLength = 50000;
const preTpl = '<pre id="pv-content-txt" tabindex="-1"></pre>';
const divTpl = '<div id="pv-content-txt" tabindex="-1"></div>';
const partTpl = '<div class="txt-part l10n-txtPart"></div>';

const updateGui = () => {
    const el = dom('#pv-content-txt')[0];
    if (!el) {
        return;
    }

    const container = dom('#pv-container')[0];
    el.style.height = container.offsetHeight + 'px';

    preview.setLabels([
        preview.item.label,
        preview.item.size + ' bytes'
    ]);
};

// The beginning of a text up to its last whole line. Without one, only a
// character that was cut in two is removed.
const cut = text => {
    const end = text.lastIndexOf('\n') + 1;
    return end ? text.slice(0, end) : text.replace(/\ufffd+$/, '');
};

// Loads the text of a file, or only the beginning if it is larger than maxSize.
const requestTextContent = item => {
    const {maxSize} = settings;

    return new Promise((resolve, reject) => {
        const xhr = new XHR();
        const callback = () => {
            if (xhr.readyState !== XHR.DONE) {
                return;
            }
            try {
                const [, total] = (/\/(\d+)$/).exec(xhr.status === 206 && xhr.getResponseHeader('Content-Range')) || [];
                const isPart = total > maxSize;
                const content = xhr.status === 416 ? '' : xhr.responseText || ''; // 416: the file is empty now
                resolve({content: isPart ? cut(content) : content, isPart});
            } catch (err) {
                reject(String(err));
            }
        };

        xhr.open('GET', item.absHref, true);
        xhr.onreadystatechange = callback;
        if (maxSize > 0 && !(item.size <= maxSize)) {
            xhr.setRequestHeader('Range', `bytes=0-${maxSize - 1}`);
            // some proxies ignore the range and send the whole file
            xhr.onprogress = ev => {
                if (ev.loaded > maxSize) {
                    resolve({content: cut(xhr.responseText.slice(0, maxSize)), isPart: true});
                    xhr.abort();
                }
            };
        }
        xhr.send();
    });
};

const render = (content, style) => {
    if (style === 1) {
        return dom(preTpl).text(content);
    } else if (style === 2) {
        const $div = dom(divTpl).html(sanitizeHtml(marked.parse(content), true));
        // lolight only reads the text and builds spans, the sanitized
        // markup stays untouched
        $div.find('pre > code').each(el => {
            if (el.textContent.length <= maxHighlightLength) {
                lolight.el(el);
            }
        });
        return $div;
    } else if (style === 3) {
        const $code = dom('<code></code>').text(content);
        if (content.length <= maxHighlightLength) {
            win.setTimeout(() => {
                lolight.el($code[0]);
            }, content.length < 20000 ? 0 : 500);
        }
        return dom(preTpl).app($code);
    }

    return dom(divTpl).text(content);
};

const load = item => {
    return requestTextContent(item)
        .catch(err => ({content: '[request failed] ' + err}))
        .then(({content, isPart}) => {
            const $el = render(content, settings.styles[item.type]);
            if (isPart) {
                $el.pre(partTpl);
                event.pub('l10n.refresh', $el);
            }
            return $el;
        });
};

const init = () => {
    if (settings.enabled) {
        preview.register(keys(settings.styles), load, updateGui);
    }
};

init();
