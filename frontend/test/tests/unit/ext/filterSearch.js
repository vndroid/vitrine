import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';
import location from '../../../../src/js/lib/core/location.js';
import server from '../../../../src/js/lib/server.js';
import view from '../../../../src/js/lib/view/view.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;

settings.filter = {enabled: true, advanced: true, debounceTime: 0};
settings.search = {enabled: true, debounceTime: 0};
const {default: base} = await import('../../../../src/js/lib/view/base.js');
await import('../../../../src/js/lib/ext/filter.js');
await import('../../../../src/js/lib/ext/search.js');

const wait = (ms = 10) => new Promise(resolve => setTimeout(resolve, ms));
const tool = id => base.$tools[0].querySelector('#' + id);
const field = id => base.$fields[0].querySelector(`input[name="${id}"]`);
const isOpen = id => {
    const isActive = tool(id).classList.contains('active');
    assert.equal(field(id).classList.contains('active'), isActive, 'the field is shown with the button');
    return isActive;
};
const open = () => ['filter', 'search'].filter(isOpen).join();
const click = id => tool(id).querySelector('img').click();
const type = async (id, text, events = ['input', 'keyup']) => {
    const input = field(id);
    input.value = text;
    events.forEach(name => input.dispatchEvent(new win.Event(name)));
    await wait();
};

// Runs a test with a folder of two files. The list is what the view got last;
// a search is answered by the test.
const withFolder = async fn => {
    view.setItems([]); // now the view leaves a refresh to the filter
    const saved = {getItem: location.getItem, request: server.request, setItems: view.setItems, setHint: view.setHint, setLocation: view.setLocation, updateItems: view.updateItems};
    const page = {list: 'folder', searches: []};
    location.getItem = () => ({content: {a: {label: 'a.jpg'}, b: {label: 'b.png'}}});
    server.request = data => new Promise(resolve => page.searches.push({
        pattern: data.search.pattern,
        answer: async (more = {}) => {
            resolve(more && {search: [], ...more});
            await wait();
        }
    }));
    view.setItems = (items, note) => {
        page.note = note;
        page.list = items.map(item => item.label).join() || 'results';
    };
    view.updateItems = (folder, items, whenEmpty) => {
        page.updated = [items.map(item => item.label).join(), whenEmpty];
    };
    view.setHint = hint => {
        page.hint = hint;
    };
    view.setLocation = () => {
        page.list = 'folder';
    };
    doc.body.replaceChildren(base.$topbar[0], base.$mainrow[0]);
    try {
        await fn(page);
    } finally {
        ['filter', 'search'].filter(isOpen).forEach(click);
        base.$fields[0].querySelectorAll('input').forEach(input => {
            input.value = '';
        });
        location.getItem = saved.getItem;
        server.request = saved.request;
        view.setItems = saved.setItems;
        view.setHint = saved.setHint;
        view.setLocation = saved.setLocation;
        view.updateItems = saved.updateItems;
    }
};

test('ext.filter and ext.search are never open at the same time', () => withFolder(async page => {
    assert.equal(open(), '');
    click('filter');
    assert.equal(open(), 'filter');
    await type('filter', 'jpg');
    assert.equal(page.list, 'a.jpg');

    click('search');
    assert.equal(open(), 'search');
    assert.equal(page.list, 'folder', 'the filter is off');
    assert.equal(doc.activeElement.name, 'search');
    assert.equal(tool('filter').querySelector('img').getAttribute('aria-expanded'), 'false');
    assert.equal(tool('search').querySelector('img').getAttribute('aria-expanded'), 'true');
    await type('search', 'x');
    await page.searches[0].answer();
    assert.equal(page.list, 'results');

    click('filter');
    assert.equal(open(), 'filter');
    assert.equal(doc.activeElement.name, 'filter');
    assert.equal(field('filter').value, 'jpg', 'the text stays');
    assert.equal(page.list, 'a.jpg', 'and works again');

    click('search');
    assert.equal(page.searches.length, 2, 'the same search is sent again');
    await page.searches[1].answer();
    assert.equal(page.list, 'results');
    click('search');
    assert.equal(open(), '');
    assert.equal(page.list, 'folder');
}));

test('ext.filter and ext.search take a text without a key', () => withFolder(async page => {
    click('filter');
    await type('filter', 'jpg', ['input']);
    assert.equal(page.list, 'a.jpg');
    click('search');
    await type('search', 'x', ['input']);
    assert.equal(page.searches.length, 1);
    await page.searches[0].answer(null);
    await type('search', 'x', ['keyup']); // e.g. enter
    assert.equal(page.searches.length, 2, 'a key without a text tries it again');
}));

test('ext.search tells when the server did not search everything', () => withFolder(async page => {
    click('search');
    await type('search', 'x');
    await page.searches[0].answer({searchPart: true});
    assert.equal(page.note, 'searchPart');
    await type('search', 'xy');
    await page.searches[1].answer();
    assert.equal(page.note, '', 'not for the next one, which was complete');
    click('filter');
    await type('filter', 'jpg');
    assert.ok(!page.note);
}));

test('ext.search does not say "no match" when nobody knows it', () => withFolder(async page => {
    click('search');
    await type('search', 're:(');
    await page.searches[0].answer({search: undefined, err: 'ERR_PATTERN'});
    assert.deepEqual([page.note, page.hint], ['patternInvalid', '']);
    await type('search', 're:(');
    assert.equal(page.searches.length, 1, 'it stays wrong');

    await type('search', 'x');
    await page.searches[1].answer({search: undefined, err: new SyntaxError('no JSON')});
    assert.deepEqual([page.note, page.hint], ['loadFailed', '']);
    await type('search', 'x');
    await page.searches[2].answer(null);
    assert.deepEqual([page.note, page.hint], ['loadFailed', ''], 'each key tries it again');
    await type('search', 'x');
    await page.searches[3].answer();
    assert.deepEqual([page.note, page.hint], ['', 'noMatch']);
}));

test('ext.filter does not stop at an expression that is not complete', () => withFolder(async page => {
    click('filter');
    for (const [text, list, note, hint] of [
        ['re:(', 'results', 'patternInvalid', ''],
        ['re:(jpg', 'results', 'patternInvalid', ''],
        ['re:(jpg)', 'a.jpg', undefined, 'noMatch'],
        ['re:(gif)', 'results', undefined, 'noMatch']
    ]) {
        await type('filter', text);
        assert.deepEqual([page.list, page.note, page.hint], [list, note, hint], text);
    }
}));

test('ext.filter follows the refresh of the folder', () => withFolder(async page => {
    const labels = (...names) => ({content: Object.fromEntries(names.map(label => [label, {label}]))});
    const refresh = folder => {
        page.updated = null;
        event.pub('location.refreshed', folder);
        return page.updated;
    };
    assert.equal(refresh(labels('a.jpg')), null, 'no filter');
    click('filter');
    assert.equal(refresh(labels('a.jpg')), null, 'without a text');
    await type('filter', 're:\\.jpg$');
    assert.deepEqual(refresh(labels('a.jpg', 'b.png', 'c.jpg')), ['a.jpg,c.jpg', 'noMatch']);
    assert.deepEqual(refresh(labels('b.png')), ['', 'noMatch']);
    await type('filter', 're:(');
    assert.equal(refresh(labels('a.jpg')), null, 'the note about the pattern stays');
    click('search');
    assert.equal(refresh(labels('a.jpg')), null);
}));

test('ext.search does not replace the list after a change to the filter', () => withFolder(async page => {
    click('search');
    await type('search', 'x');
    assert.ok(field('search').classList.contains('pending'));
    click('filter');
    assert.ok(!field('search').classList.contains('pending'));
    await type('filter', 'png');
    await page.searches[0].answer();
    assert.equal(page.list, 'b.png');
}));

test('ext.search is not sent for a text typed right before a change to the filter', () => withFolder(async page => {
    click('search');
    const input = field('search');
    input.value = 'x';
    input.dispatchEvent(new win.Event('keyup'));
    click('filter');
    await wait();
    assert.equal(page.searches.length, 0);
    assert.equal(open(), 'filter');
}));
