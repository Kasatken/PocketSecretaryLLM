import { createStore, useStore } from '../../lib/store'

/** Достали ли сделанное из кармана посмотреть. Нажимают на корешки у кармана, а карточки раскладываются на «Сегодня». */
export const doneShown = createStore(false)
export const useDoneShown = () => useStore(doneShown)
