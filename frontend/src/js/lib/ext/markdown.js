import {marked} from 'marked';
import util from '../util/index.js';
import allsettings from '../core/settings.js';
const {each, sanitizeHtml, sanitizeNodes} = util;


const win = global.window;
const doc = win.document;
// the server only sends usable ones, or null without a list
const {allowedHosts} = Object.assign({allowedHosts: null}, allsettings.external);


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

// The same rules as those of a Content-Security-Policy, which the page has, too:
// "*.example.com" is not "example.com", and only a host with a port has another
// port than the usual one.
const isAllowed = url => (/^https?:$/).test(url.protocol) && (allowedHosts || []).some(host => {
    const [name, port = ''] = host.split(':');
    const isSameName = name.startsWith('*.') ? url.hostname.endsWith(name.slice(1)) : url.hostname === name;
    return isSameName && (port ? port === (url.port || (url.protocol === 'https:' ? '443' : '80')) : !url.port);
});

// The name of the file is a link instead, or only a text if it is in a link.
const replaceByLink = (el, url) => {
    const link = doc.createElement(url && !el.closest('a') ? 'a' : 'span');
    link.textContent = el.alt || url && fileNameOf(url) || (el.localName === 'img' ? 'image' : el.localName);
    link.className = 'foreign';
    if (link.localName === 'a') {
        link.href = url.href;
        link.rel = 'noopener noreferrer';
    }
    el.replaceWith(link);
};

const checkImage = img => {
    const url = urlOf(img.getAttribute('src'));
    if (!url || !isOwn(url) && !isAllowed(url)) {
        replaceByLink(img, url);
        return;
    }
    img.setAttribute('loading', 'lazy');
    if (!isOwn(url)) {
        img.setAttribute('referrerpolicy', 'no-referrer');
        // also if it redirects to a host that is not allowed
        img.addEventListener('error', () => replaceByLink(img, url));
    }
};

// Audio and video files start on a click only, nothing is loaded before.
const checkPlayer = player => {
    let first = null;
    each([player, ...player.querySelectorAll('source')], el => {
        const src = el.getAttribute('src');
        const url = src && urlOf(src);
        first = first || url;
        if (src && !(url && (isOwn(url) || isAllowed(url)))) {
            el.removeAttribute('src');
        }
        if (el !== player && !el.hasAttribute('src')) {
            el.remove();
        }
    });
    if (!player.hasAttribute('src') && !player.querySelector('source')) {
        replaceByLink(player, first);
        return;
    }
    player.removeAttribute('autoplay');
    player.setAttribute('controls', '');
    player.setAttribute('preload', 'none');
};

// The nodes of a Markdown file. They load nothing from other servers, except
// for the pictures, audio and video files of the allowed hosts.
const render = content => {
    const nodes = sanitizeNodes(marked.parse(content));
    each(nodes.querySelectorAll('img'), checkImage);
    each(nodes.querySelectorAll('audio, video'), checkPlayer);
    each(nodes.querySelectorAll('source'), el => {
        if (!el.closest('audio, video')) {
            el.remove();
        }
    });
    // the classes of the page are not for the file
    each(nodes.querySelectorAll('[class]:not(.foreign)'), el => {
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

// A file that somebody opened may load pictures from everywhere, unless there
// is a list of hosts.
const showOpened = (el, content) => {
    if (allowedHosts) {
        el.replaceChildren(render(content));
    } else {
        el.innerHTML = sanitizeHtml(marked.parse(content));
    }
};

export {decode, render, showOpened};
