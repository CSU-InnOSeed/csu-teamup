type Example = { title: string; description: string; tags: string[] }

export const examples: Record<string, Example> = {
  SPORT: {
    title: '周五晚羽毛球双打，还差两人',
    description: '先热身，再轮换双打。自带球拍，球我来准备。',
    tags: ['新手友好', '休闲局', '进阶局', '自带装备'],
  },
  COMPETITION: {
    title: '数学建模组队，找一位编程队友',
    description: '已有建模和论文分工，想找会 Python 的同学，周末一起练一道真题。',
    tags: ['建模', '编程', '论文写作', '长期备赛'],
  },
  STUDY: {
    title: '图书馆高数期末复习搭子',
    description: '先各自刷题，最后半小时一起对答案、讲错题。',
    tags: ['安静自习', '互相答疑', '考前复习', '每日打卡'],
  },
  GAME: {
    title: '今晚开黑，五排差一位',
    description: '打两三局，能开语音更好，输赢都放轻松。',
    tags: ['休闲开黑', '排位上分', '语音交流', '固定队'],
  },
  OTHER: {
    title: '周末一起逛校园市集',
    description: '在校门口集合，逛一小时左右，结束后自由安排。',
    tags: ['新手友好', '周末', '随到随走', '长期搭子'],
  },
}
