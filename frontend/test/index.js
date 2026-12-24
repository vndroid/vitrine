const run = async () => {
    if (!global.window) {
        const {JSDOM} = await import('jsdom');
        // a real origin, so localStorage is available
        global.window = new JSDOM('', {url: 'http://localhost/'}).window;
    }

    const {default: scar} = await import('scar');
    const {default: pin} = await import('./util/pin.js');

    await import('./tests/premisses.js');
    await import('./tests/unit/core/event.js');
    await import('./tests/unit/core/format.js');
    await import('./tests/unit/core/store.js');
    await import('./tests/unit/core/stylesheets.js');
    await import('./tests/unit/colors.js');
    await import('./tests/unit/pre.js');
    await import('./tests/unit/util/naturalCmp.js');
    await import('./tests/unit/util/parsePatten.js');
    await import('./tests/unit/util/stopEvent.js');
    await import('./tests/unit/util/withVersion.js');
    await import('./tests/unit/util/sanitizeHtml.js');
    await import('./tests/unit/util/customHtml.js');
    await import('./tests/unit/ext/previewPkg.js');
    await import('./tests/unit/ext/previewAr.js'); // needs the configuration of previewPkg.js
    await import('./tests/unit/core/location.js');
    await import('./tests/unit/ext/custom.js');
    await import('./tests/unit/ext/download.js');
    await import('./tests/unit/ext/thumbnails.js');
    await import('./tests/unit/view/position.js');
    await import('./tests/unit/view/viewmode.js');
    await import('./tests/unit/view/colorscheme.js');

    pin.pin_html();
    const suite = await scar.test.run({sync: true});
    if (suite.failed_count) throw new Error(`${suite.failed_count} tests failed`);
};

export const testRun = run();
