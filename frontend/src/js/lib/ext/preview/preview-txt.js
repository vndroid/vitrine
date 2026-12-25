import lolight from 'lolight';
import {marked} from 'marked';
import util from '../../util/index.js';
import allsettings from '../../core/settings.js';
import preview from './preview.js';
const {keys, dom, sanitizeHtml} = util;


const win = global.window;
const XHR = win.XMLHttpRequest;
const settings = Object.assign({
    enabled: false,
    styles: {}
}, allsettings['preview-txt']);
// larger files and code blocks are shown without highlighting: its time grows
// with the square of the length, 200 KB would block the page for 13 seconds
const maxHighlightLength = 50000;
const preTpl = '<pre id="pv-content-txt" tabindex="-1"></pre>';
const divTpl = '<div id="pv-content-txt" tabindex="-1"></div>';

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

const requestTextContent = href => {
    return new Promise((resolve, reject) => {
        const xhr = new XHR();
        const callback = () => {
            if (xhr.readyState === XHR.DONE) {
                try {
                    resolve(xhr.responseText || '');
                } catch (err) {
                    reject(String(err));
                }
            }
        };

        xhr.open('GET', href, true);
        xhr.onreadystatechange = callback;
        xhr.send();
    });
};

const load = item => {
    return requestTextContent(item.absHref)
        .catch(err => '[request failed] ' + err)
        .then(content => {
            const style = settings.styles[item.type];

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
        });
};

const init = () => {
    if (settings.enabled) {
        preview.register(keys(settings.styles), load, updateGui);
    }
};

init();
