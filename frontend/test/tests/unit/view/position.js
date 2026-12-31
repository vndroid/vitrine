import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import Item from '../../../../src/js/lib/model/item.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');
const {default: view} = await import('../../../../src/js/lib/view/view.js');

const height = 35;
const content = base.$content[0];
const proto = win.Element.prototype;
const rows = () => [...content.querySelectorAll('.item')];

// jsdom has no layout: rows of one height, one below the other, in the order
// of their names like with the sort extension
const withLayout = fn => {
    const {getBoundingClientRect} = proto;
    proto.getBoundingClientRect = function getRect() {
        const idx = rows().map(el => el._item.label).sort().indexOf(this._item && this._item.label);
        const top = idx < 0 ? 0 : idx * height - content.scrollTop;
        return {top, bottom: top + height};
    };
    try {
        fn();
    } finally {
        proto.getBoundingClientRect = getBoundingClientRect;
        content.scrollTop = 0;
    }
};

test('view keeps the focus in the list when its row goes', () => {
    doc.body.replaceChildren(base.$mainrow[0]);
    const items = [...'cde'].map(name => Item.get({href: '/focus/' + name, time: 1, size: 1}));
    const folder = {content: items};
    view.setLocation(folder);
    const link = idx => items[idx].$view.find('a')[0];
    link(1).focus();
    const refresh = list => event.pub('location.refreshed', Object.assign(folder, {content: list}));
    refresh(items.slice(1));
    assert.equal(doc.activeElement, link(1), 'another row went');
    refresh(items.slice(2));
    assert.equal(doc.activeElement, content);
    doc.activeElement.blur();
    view.setLocation(folder);
    assert.equal(doc.activeElement, doc.body, 'the list does not take the focus');
});

test('view keeps the visible rows in place while others come and go', () => withLayout(() => {
    doc.body.replaceChildren(base.$mainrow[0]);
    const get = name => Item.get({href: '/position/' + name, time: 1, size: 1});
    const items = [...'cdefghij'].map(get);
    const folder = {content: items};
    const place = label => rows().find(el => el._item.label === label).getBoundingClientRect().top;
    const refresh = (added, removed) => {
        const gone = removed.map(get);
        folder.content = folder.content.filter(item => !gone.includes(item)).concat(added.map(get));
        event.pub('location.refreshed', folder);
    };
    view.setLocation(folder);

    refresh(['b'], []);
    assert.equal(content.scrollTop, 0, 'new rows are seen at the top');

    content.scrollTop = 3 * height + 10;
    assert.equal(place('e'), -10);
    refresh(['a'], []);
    assert.equal(place('e'), -10, 'one more above');
    refresh([], ['a', 'c']);
    assert.equal(place('e'), -10, 'two less above');
    refresh(['z'], ['h']);
    assert.equal(place('e'), -10, 'changes below');
    refresh(['a'], ['e']);
    assert.equal(place('f'), height - 10, 'the next one when the first row goes');
    refresh([], []);
    assert.equal(place('f'), height - 10);
}));
