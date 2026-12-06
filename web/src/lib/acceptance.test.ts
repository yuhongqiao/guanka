import { describe, expect, it } from 'vitest'
import { acceptanceLines } from './acceptance'

describe('acceptanceLines', () => {
  it('drops blank lines', () => {
    expect(acceptanceLines(' 退货成功 \n\n 库存加回\n')).toEqual(['退货成功', '库存加回'])
    expect(acceptanceLines('  \n')).toEqual([])
  })

  it('strips one leading list marker', () => {
    const cases: [string, string][] = [
      ['- 积分不够时不能兑换', '积分不够时不能兑换'],
      ['* 星号', '星号'],
      ['+ 加号', '加号'],
      ['1. 第一条', '第一条'],
      ['1) 另一种', '另一种'],
      ['10. 第十条', '第十条'],
      ['12) 第十二', '第十二'],
      ['没有符号', '没有符号'],
      ['行中间的 - 保留', '行中间的 - 保留'],
      ['-1 不是列表', '-1 不是列表'],
      ['- - twice', '- twice'],
      ['(1) 不是', '(1) 不是'],
      ['1.item', '1.item'],
      ['+', '+'],
    ]
    for (const [input, want] of cases) {
      expect(acceptanceLines(input)).toEqual([want])
    }
    expect(acceptanceLines('- \n* \n+ \n1. \n12) \n')).toEqual([])
  })
})
