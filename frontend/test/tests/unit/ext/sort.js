import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import store from '../../../../src/js/lib/core/store.js';
import event from '../../../../src/js/lib/core/event.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;

// The default is descending here.
const checkChoice = (add, click, order) => {
    const refresh = () => event.pub('view.changed', [], []);
    store.put('ext/sort', {column: 0, reverse: false}); // the default of an older version
    event.pub('view.changed', add(), []);
    assert.equal(order(), 'fdb', 'the default');
    click('date');
    assert.equal(order(), 'bdf'); // 0, 2, 4
    assert.deepEqual(store.get('ext/sort'), {column: '1', reverse: false});
    click('label');
    refresh();
    assert.equal(order(), 'bdf', 'the choice, not the default');
    click('label');
    refresh();
    assert.equal(order(), 'fdb');
    click('label');
};

test('ext.sort keeps the choice of the visitor and only moves the rows that have to', async () => {
    const {sort} = settings;
    settings.sort = {enabled: true, column: 0, reverse: true};
    doc.body.innerHTML = '<ul id="items"><li class="header"><a class="label"></a><a class="date"></a><a class="size"></a></li><li class="item folder-parent"></li></ul>';
    const $items = doc.getElementById('items');
    await import('../../../../src/js/lib/ext/sort.js');

    const items = [];
    const add = (...labels) => {
        const added = labels.map(label => {
            const $view = dom('<li class="item"></li>').appTo('#items');
            const item = {label, time: label.charCodeAt(0) % 7, size: 1, isFolder: () => false, $view};
            $view[0]._item = item;
            items.push(item);
            return item;
        });
        return added;
    };
    const order = () => [...$items.querySelectorAll('.item:not(.folder-parent)')].map(el => el._item.label).join('');
    const observer = new win.MutationObserver(() => null);
    observer.observe($items, {childList: true});
    // the labels of the rows that were taken out or put in
    const moved = fn => {
        observer.takeRecords();
        fn();
        const nodes = observer.takeRecords().flatMap(record => [...record.addedNodes, ...record.removedNodes]);
        return [...new Set(nodes.filter(el => el._item).map(el => el._item.label))].sort().join('');
    };

    const click = name => $items.querySelector(`a.${name} img`).click();
    checkChoice(() => add('d', 'b', 'f'), click, order);
    assert.equal(moved(() => event.pub('view.changed', [], [])), '', 'nothing changed');
    assert.equal(moved(() => event.pub('view.changed', add('c', 'a', 'g', 'e'), [])), 'aceg', 'only the new ones');
    assert.equal(order(), 'abcdefg');
    items.find(item => item.label === 'a').label = 'z';
    event.pub('view.changed', [], []);
    assert.equal(order(), 'bcdefgz', 'the order of the old ones changed');
    click('label');
    assert.equal(order(), 'zgfedcb', 'reversed');
    click('label');
    assert.ok($items.children[1].classList.contains('folder-parent'));

    observer.disconnect();
    doc.body.innerHTML = '';
    settings.sort = sort;
});
