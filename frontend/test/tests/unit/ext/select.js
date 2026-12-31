import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;

// its own list, the one of the view belongs to the other tests
const content = doc.createElement('div');
content.id = 'content';
const other = doc.getElementById('content');
other.replaceWith(content);
settings.select = {enabled: true, clickndrag: true, checkboxes: false};
await import('../../../../src/js/lib/ext/select.js');
content.replaceWith(other);
const rect = content.querySelector('#selection-rect');

// Rows with a height of 10, their places come from their order.
const createRows = names => {
    const $items = doc.createElement('ul');
    $items.id = 'items';
    for (const name of names) {
        const el = doc.createElement('li');
        el.className = 'item';
        el._item = {label: name};
        el.getBoundingClientRect = () => {
            const top = 10 * [...$items.children].indexOf(el);
            return {left: 0, top, right: 100, bottom: top + 9};
        };
        $items.append(el);
    }
    return $items;
};

const drag = (from, to, onMove = () => {}) => {
    const fire = (target, type, y) => target.dispatchEvent(new win.MouseEvent(type, {bubbles: true, button: 0, clientX: 5, clientY: y}));
    content.getBoundingClientRect = () => ({left: 0, top: 0, right: 100, bottom: 100});
    Reflect.defineProperty(content, 'offsetWidth', {value: 100, configurable: true});
    rect.getBoundingClientRect = () => {
        const top = parseFloat(rect.style.top);
        return {left: 5, top, right: 6, bottom: top + parseFloat(rect.style.height)};
    };
    let selected = null;
    const sub = items => {selected = items.map(item => item.label).join('');};
    event.sub('selection', items => sub(items));
    fire(content, 'mousedown', from);
    fire(doc, 'mousemove', to);
    onMove();
    fire(doc, 'mouseup', to);
    return selected;
};

test('ext.select selects what is under the rectangle', () => {
    const $items = createRows(['a', 'b', 'c', 'd', 'e']);
    doc.body.prepend(content);
    content.append($items);
    assert.equal(drag(11, 28), 'bc');
    // sorted, but the first and the last row stay where they are
    $items.insertBefore($items.children[3], $items.children[1]); // a d b c e
    assert.equal(drag(11, 28), 'db');
    // a refresh while the mouse is moved
    assert.equal(drag(11, 28, () => {
        $items.insertBefore($items.children[3], $items.children[1]); // a c d b e
        event.pub('view.changed', [], []);
    }), 'cd');
    content.remove();
    event.pub('selection', []);
});
