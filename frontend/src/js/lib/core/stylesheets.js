const win = global.window;
const doc = win.document;

// Stylesheets of other servers, like the ones for fonts, come with
// media="print" and the real value in this attribute (page.go): the browser
// does not hold the page for them, they apply as soon as they are loaded.
const attr = 'data-media';
// The page starts without them, and without their fonts, if they need longer
// than this (ms, from the start of the script): a server that does not answer
// must not keep it blank. Fonts from the cache are there at once.
const limit = 200;
const started = win.performance.now();
let onSettled = () => {};


const settle = ev => {
    const link = ev.target;
    if (link.localName === 'link' && link.hasAttribute(attr)) {
        if (ev.type === 'load') {
            link.media = link.getAttribute(attr);
            // otherwise text is invisible while its font is on the way (Firefox
            // ignores this, there the address of the fonts needs display=swap)
            doc.fonts.forEach(font => {
                if (font.display === 'auto') {
                    font.display = 'swap';
                }
            });
        }
        link.removeAttribute(attr);
        onSettled();
    }
};
doc.addEventListener('load', settle, true);
doc.addEventListener('error', settle, true);

const allSettled = () => new Promise(resolve => {
    onSettled = () => doc.querySelector(`link[${attr}]`) || resolve();
    onSettled();
});

const loadFonts = () => {
    const {fontFamily} = win.getComputedStyle(doc.body);
    return Promise.all(['', 'bold '].map(weight => doc.fonts.load(`${weight}16px ${fontFamily}`)));
};

// resolves when the page can start; call it when the document is complete
const ready = () => Promise.race([
    allSettled().then(loadFonts).catch(() => {}),
    new Promise(resolve => win.setTimeout(resolve, started + limit - win.performance.now()))
]);


export default {
    ready
};
