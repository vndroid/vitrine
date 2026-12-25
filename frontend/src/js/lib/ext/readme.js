import {marked} from 'marked';
import util from '../util/index.js';
import event from '../core/event.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import view from '../view/view.js';
import highlight from './preview/highlight.js';
import loadText from './preview/load-text.js';
const {each, values, dom, sanitizeNodes} = util;


const win = global.window;
const doc = win.document;
const settings = Object.assign({
    enabled: false,
    maxSize: 102400
}, allsettings.readme);
const tpl =
        `<section id="content-readme" class="hidden" aria-labelledby="readme-name">
            <a id="readme-name"><img src="${resource.icon('txt-md')}" alt=""/><span></span></a>
            <div class="markdown"></div>
            <a class="readme-part l10n-readmePart hidden"></a>
        </section>`;
const $readme = dom(tpl);
const $name = $readme.find('#readme-name');
const $text = $readme.find('.markdown');
const $part = $readme.find('.readme-part');
// the file and its version that are shown or on their way
let shown = null;
let shownKey = '';
let isVisible = true;


// only this name, no other spelling
const findReadme = folder => values(folder.content).find(item => item.label === 'README.md' && !item.isFolder());

const urlOf = href => {
    try {
        return new win.URL(href, doc.baseURI);
    } catch {
        return null;
    }
};

const decode = text => {
    try {
        return decodeURIComponent(text);
    } catch {
        return text;
    }
};

const fileNameOf = url => decode(url.pathname.split('/').pop());

const isOwn = url => url.origin === win.location.origin || url.protocol === 'data:';

// Opening a folder must not tell other servers about it. The name of the image
// is a link instead, or only a text if it is in a link already.
const replaceForeignImage = img => {
    const url = urlOf(img.getAttribute('src'));
    if (url && isOwn(url)) {
        img.setAttribute('loading', 'lazy');
        return;
    }
    const el = doc.createElement(url && !img.closest('a') ? 'a' : 'span');
    el.textContent = img.alt || url && fileNameOf(url) || 'image';
    el.className = 'foreign-image';
    if (url && el.localName === 'a') {
        el.href = url.href;
    }
    img.replaceWith(el);
};

const render = content => {
    const nodes = sanitizeNodes(marked.parse(content));
    each(nodes.querySelectorAll('img'), replaceForeignImage);
    // the classes of the page are not for the file
    each(nodes.querySelectorAll('[class]:not(.foreign-image)'), el => {
        const [language] = (/\blanguage-\S+/).exec(el.className) || [''];
        el.className = language;
    });
    each(nodes.querySelectorAll('a[href]'), el => {
        if (el.origin !== win.location.origin) {
            el.rel = 'noopener noreferrer';
        }
    });
    // a wide table scrolls, not the page
    each(nodes.querySelectorAll('table'), el => {
        const box = doc.createElement('div');
        box.className = 'table';
        el.replaceWith(box);
        box.append(el);
    });
    return nodes;
};

const update = folder => {
    const item = folder && findReadme(folder);
    if (!item || !item.size) {
        shown = null;
        shownKey = '';
        $readme.hide();
        return;
    }

    const key = [item.absHref, item.time, item.size].join(' ');
    if (key === shownKey) {
        $readme.show();
        return;
    }
    if (shown !== item) {
        $readme.hide();
    }
    shown = item;
    shownKey = key;

    loadText(item, settings.maxSize).catch(() => ({isFailed: true})).then(({content, isPart, isFailed}) => {
        // another folder or a newer version of the file
        if (key !== shownKey) {
            return;
        }
        if (isFailed) {
            update(null);
            return;
        }
        $text[0].replaceChildren(render(content));
        $text.find('pre > code[class^="language-"]').each(el => {
            highlight(el, {language: el.className.slice('language-'.length)});
        });
        $name.attr('href', item.absHref).find('span').text(item.label);
        $part.attr('href', item.absHref);
        if (isPart) {
            $part.show();
        } else {
            $part.hide();
        }
        if (isVisible) {
            $readme.show();
        }
    });
};

// like a click on the file in the list
const open = ev => {
    if (ev.ctrlKey || ev.metaKey || ev.shiftKey || !shown || !shown.$view) {
        return;
    }
    ev.preventDefault();
    shown.$view.find('a')[0].click();
};

const slugOf = text => text.trim().toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu, '').replace(/ /g, '-');

// Links to a heading, like "#usage". The headings have no id, because one
// could be the same as an id of the page.
const onTextClick = ev => {
    const link = ev.target.closest('a[href^="#"]');
    if (!link) {
        return;
    }
    ev.preventDefault();
    const target = decode(link.hash.slice(1)).toLowerCase();
    const counts = {};
    const heading = [...$text[0].querySelectorAll('h1, h2, h3, h4, h5, h6')].find(el => {
        const slug = slugOf(el.textContent);
        counts[slug] = (counts[slug] || 0) + 1;
        return target === (counts[slug] > 1 ? `${slug}-${counts[slug] - 1}` : slug);
    });
    if (heading) {
        heading.tabIndex = -1;
        heading.focus({preventScroll: true});
        heading.scrollIntoView();
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    view.$el[0].after($readme[0]);
    $name.on('click', open);
    $part.on('click', open);
    $text.on('click', onTextClick);

    event.sub('view.location.shown', folder => {
        isVisible = true;
        update(folder);
    });
    event.sub('view.location.hidden', () => {
        isVisible = false;
        $readme.hide();
    });
    event.sub('location.refreshed', folder => {
        if (isVisible) {
            update(folder);
        }
    });
};


init();
