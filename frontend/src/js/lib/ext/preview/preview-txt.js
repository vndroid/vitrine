import util from '../../util/index.js';
import event from '../../core/event.js';
import allsettings from '../../core/settings.js';
import {showOpened} from '../markdown.js';
import highlight from './highlight.js';
import isText from './is-text.js';
import loadText from './load-text.js';
import preview from './preview.js';
const {keys, dom} = util;


const settings = Object.assign({
    enabled: false,
    maxSize: 1048576,
    styles: {}
}, allsettings['preview-txt']);
// Larger files and code blocks are shown without colors. A worker finds them, but
// to show them takes the page up to 0.3 seconds for 200 KB, four times as long
// on slow devices.
const maxHighlightLength = 200000;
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

// A crafted file can be nested too deeply for the parser.
const canShowOpened = (el, content) => {
    try {
        showOpened(el, content);
        return true;
    } catch {
        return false;
    }
};

const render = (content, item) => {
    const style = settings.styles[item.type];

    if (style === 1) {
        return dom(preTpl).text(content);
    } else if (style === 2) {
        const $div = dom(divTpl).addCls('markdown');
        if (!canShowOpened($div[0], content)) {
            return dom(preTpl).text(content);
        }
        $div.find('pre > code[class*="language-"]').each(el => {
            if (el.textContent.length <= maxHighlightLength) {
                highlight(el, {language: (/language-(\S+)/).exec(el.className)[1]});
            }
        });
        return $div;
    } else if (style === 3) {
        const $code = dom('<code></code>').text(content);
        if (content.length <= maxHighlightLength) {
            highlight($code[0], {label: item.label});
        }
        return dom(preTpl).app($code);
    }

    return dom(divTpl).text(content);
};

const load = item => {
    return loadText(item, settings.maxSize)
        .catch(() => ({isFailed: true}))
        .then(({content, isPart, isFailed}) => {
            if (isFailed) {
                // not the error page of the server as the text of the file
                return preview.unsupported(item, 'fileFailed');
            }
            const $el = render(content, item);
            if (isPart) {
                $el.pre(partTpl);
                event.pub('l10n.refresh', $el);
            }
            return $el;
        });
};

const init = () => {
    if (settings.enabled) {
        const types = keys(settings.styles);
        preview.register(types, load, updateGui);
        if (types.includes('txt-ts')) {
            preview.registerCheck(item => item.type === 'vid-ts' && (/\.m?ts$/i).test(item.label), 'txt-ts', isText);
        }
    }
};

init();
