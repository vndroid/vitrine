import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import langs from '../../../../src/js/lib/core/langs.js';
import store from '../../../../src/js/lib/core/store.js';
import server from '../../../../src/js/lib/server.js';
await import('../../../../src/js/lib/ext/l10n.js');

const {test, assert} = scar;
const win = global.window;
const root = win.document.documentElement;
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));

test('ext.l10n chooses the fonts for Chinese, Japanese, and Korean', async () => {
    const {request} = server;
    const stored = store.get('ext/l10n');
    const known = {...langs};
    server.request = async () => ({l10n: {}});
    Object.assign(langs, {de: 'deutsch', ja: '日本語', 'zh-cn': '简体中文', 'zh-tw': '正體中文'});
    const fonts = async (language, languages) => {
        store.put('ext/l10n', language);
        Reflect.defineProperty(win.navigator, 'languages', {value: languages, configurable: true});
        event.pub('view.changed', [], []);
        await wait(5);
        assert.equal(root.lang, language);
        return root.getAttribute('data-cjk');
    };
    // the language of the page
    assert.equal(await fonts('zh-cn', ['en-US', 'ja']), 'sc');
    assert.equal(await fonts('zh-tw', ['zh-CN']), 'tc');
    assert.equal(await fonts('ja', ['ja']), 'jp');
    // or the first one of the browser
    assert.equal(await fonts('en', ['en-US', 'en', 'ko-KR', 'ja']), 'kr');
    assert.equal(await fonts('en', ['zh-HK', 'zh']), 'tc');
    assert.equal(await fonts('en', ['zh-Hant']), 'tc');
    assert.equal(await fonts('en', ['zh-Hans-HK']), 'sc');
    assert.equal(await fonts('de', ['zh-SG']), 'sc');
    assert.equal(await fonts('de', ['de-DE', 'jam', 'kok']), null, 'other languages');
    assert.equal(await fonts('en', undefined), null);

    Reflect.deleteProperty(win.navigator, 'languages');
    Object.keys(langs).forEach(key => key in known || Reflect.deleteProperty(langs, key));
    store.put('ext/l10n', stored);
    server.request = request;
    event.pub('view.changed', [], []);
    await wait(5);
});
