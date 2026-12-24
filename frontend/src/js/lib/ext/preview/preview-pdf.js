import util from '../../util/index.js';
import settings from '../../core/settings.js';
import colorscheme from '../../view/colorscheme.js';
import preview from './preview.js';
const {dom} = util;


const win = global.window;
const tpl = '<iframe id="pv-content-pdf"></iframe>';

// The viewer loads its scripts, worker and fonts by relative addresses. The
// version is part of its path, so after an upgrade a CDN that caches by
// address can't mix files of two PDF.js releases.
const viewerHref = () => {
    const version = settings.assetVersion;
    const folder = version ? `pdfjs-${encodeURIComponent(version)}` : 'pdfjs';
    return `${settings.publicHref}${folder}/web/viewer.html`;
};

// Esc first closes what is open inside the viewer, then the preview. Some
// parts of the viewer close without cancelling the event, so their state is
// read before the viewer handles the key.
const closeOnEsc = (viewerWin, app) => {
    let close = false;

    viewerWin.addEventListener('keydown', ev => {
        close = ev.key === 'Escape' && !ev.isComposing &&
            !(app.findBar && app.findBar.opened) &&
            !(app.secondaryToolbar && app.secondaryToolbar.isOpen) &&
            !(app.pdfViewer && app.pdfViewer.isInPresentationMode) &&
            !viewerWin.document.querySelector('dialog[open]');
    }, true);
    viewerWin.addEventListener('keydown', ev => {
        if (close && !ev.defaultPrevented) {
            ev.preventDefault();
            preview.exit();
        }
    });
};

// Offers the download for a file the viewer can't open.
const fail = (el, item) => {
    if (el.isConnected) {
        preview.replace(preview.unsupported(item));
    }
};

// The viewer announces itself on the document of the embedding page before
// it opens the file.
const onViewerLoaded = ev => {
    const el = dom('#pv-content-pdf')[0];
    const viewerWin = ev.detail && ev.detail.source;
    if (!el || !viewerWin || el.contentWindow !== viewerWin) {
        return;
    }

    // 0 (the default) follows the browser
    viewerWin.PDFViewerApplicationOptions.set('viewerCssTheme', {light: 1, dark: 2}[colorscheme.get()] || 0);

    const item = preview.item;
    const app = viewerWin.PDFViewerApplication;
    closeOnEsc(viewerWin, app);
    app.initializedPromise.then(() => {
        app.eventBus.on('documenterror', () => {
            // a document that is open stays, even if some pages are broken
            if (!app.pdfDocument) {
                fail(el, item);
            }
        });
    });
};

const load = item => {
    const viewer = new win.URL(viewerHref(), win.location.href);
    viewer.searchParams.set('file', new win.URL(item.absHref, win.location.href).href);

    const $el = dom(tpl);
    const el = $el[0];
    return $el
        .attr('title', item.label)
        .on('load', () => {
            if (el.contentWindow.PDFViewerApplication) {
                // keys scroll the document, like in a PDF tab of the browser
                el.contentWindow.focus();
            } else {
                // not the viewer (error page) or its scripts did not run
                fail(el, item);
            }
        })
        .attr('src', viewer.href);
};

if (settings.preview?.enabled !== false && settings['preview-pdf']?.enabled) {
    win.document.addEventListener('webviewerloaded', onViewerLoaded);
    preview.register(['x-pdf'], load);
}
