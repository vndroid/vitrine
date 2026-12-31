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

test('ext.l10n finds the translation for the language of the browser', async () => {
    const {request} = server;
    const stored = store.get('ext/l10n');
    const known = {...langs};
    server.request = async () => ({l10n: {}});
    ['de', 'en', 'fi', 'ko', 'nb', 'pt-br', 'pt-pt', 'zh-cn', 'zh-tw'].forEach(isoCode => {
        langs[isoCode] = isoCode;
    });
    store.put('ext/l10n', null);
    const expected = {
        'zh-CN': 'zh-cn', 'zh-SG': 'zh-cn', zh: 'zh-cn', 'zh-Hans-CN': 'zh-cn', 'zh-Hans-HK': 'zh-cn',
        'zh-TW': 'zh-tw', 'zh-HK': 'zh-tw', 'zh-MO': 'zh-tw', 'zh-Hant': 'zh-tw', 'zh-Hant-TW': 'zh-tw',
        pt: 'pt-br', 'pt-BR': 'pt-br', 'pt-PT': 'pt-pt', 'pt-AO': 'pt-pt',
        no: 'nb', 'nn-NO': 'nb', 'nb-NO': 'nb', de: 'de', 'de-AT': 'de', 'en-US': 'en', 'ko-KR': 'ko',
        // not Finnish and Korean, their codes only begin like that
        fil: 'en', 'fil-PH': 'en', kok: 'en', '': 'en'
    };
    for (const [language, isoCode] of Object.entries(expected)) {
        Reflect.defineProperty(win.navigator, 'language', {value: language, configurable: true});
        event.pub('view.changed', [], []);
        await wait(1);
        assert.equal(root.lang, isoCode, language);
    }

    // a visitor's own choice comes first
    store.put('ext/l10n', 'de');
    Reflect.defineProperty(win.navigator, 'language', {value: 'zh-HK', configurable: true});
    event.pub('view.changed', [], []);
    await wait(1);
    assert.equal(root.lang, 'de');

    Reflect.deleteProperty(win.navigator, 'language');
    Object.keys(langs).forEach(key => key in known || Reflect.deleteProperty(langs, key));
    store.put('ext/l10n', stored);
    server.request = request;
    event.pub('view.changed', [], []);
    await wait(5);
});

// Runs a test with a server that answers when it is told to. The waiting time
// between two tries passes at once and is noted.
const withServer = async fn => {
    const {request} = server;
    const {setTimeout: original} = win;
    const stored = store.get('ext/l10n');
    const open = [];
    const waits = [];
    const answer = async (code, response) => {
        const idx = open.findIndex(({l10n}) => l10n.join() === code);
        open.splice(idx, 1)[0].resolve(response);
        await wait(5);
    };
    const choose = code => {
        store.put('ext/l10n', code);
        event.pub('view.changed', [], []);
        return wait(5);
    };
    server.request = ({l10n}) => new Promise(resolve => open.push({l10n, resolve}));
    win.setTimeout = (cb, ms) => {
        waits.push(ms);
        return Reflect.apply(original, win, [cb, 0]);
    };
    win.document.body.innerHTML = '<p class="l10n-name"></p>';
    const state = () => [root.lang, win.document.querySelector('p').textContent].join();
    try {
        await fn({open, waits, answer, choose, state});
    } finally {
        win.setTimeout = original;
        server.request = request;
        win.document.body.innerHTML = '';
        await choose(stored);
    }
};

test('ext.l10n asks again for a language without an answer', () => withServer(async ({open, waits, answer, choose, state}) => {
    const codes = {hu: 'magyar', lv: 'latviešu', ro: 'română'};
    const texts = code => ({l10n: {[code]: {name: 'name ' + code}}});
    Object.assign(langs, codes);
    await choose('en');
    await choose('hu');
    await answer('hu', {err: new SyntaxError('no JSON'), txt: ''});
    assert.equal(state(), 'en,Name', 'not English with the name of another language');
    await answer('hu', null);
    await answer('hu', texts('hu'));
    assert.equal(state(), 'hu,name hu');
    assert.deepEqual([waits, open.length], [[1000, 2000], 0]);

    choose('lv');
    await choose('hu');
    await answer('lv', texts('lv'));
    assert.equal(state(), 'hu,name hu', 'the last choice wins, not the last answer');

    await choose('ro');
    await answer('ro', {err: 'ERR_DISABLED', msg: 'l10n disabled'});
    assert.deepEqual([state(), waits.length, open.length], ['ro,Name', 2, 0], 'an error of the API is an answer');
    Object.keys(codes).forEach(key => Reflect.deleteProperty(langs, key));
}));
