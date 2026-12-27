import util from '../util/index.js';
import server from '../server.js';
import Item from '../model/item.js';
const {values, map} = util;


// Resolves to the files next to an item that the page may see. In search results
// only a part of them is known: the server is asked.
const getSiblings = async item => {
    const {parent} = item;
    if (!parent) {
        return [];
    }
    let items = values(parent.content);
    if (!parent.isCurrentFolder()) {
        const json = await server.request({action: 'get', items: {href: parent.absHref, what: 1}});
        items = map(json && json.items, data => Item.get(data)).filter(other => other && other.parent === parent);
    }
    return items.filter(other => other !== item && !other.isFolder());
};


export default getSiblings;
