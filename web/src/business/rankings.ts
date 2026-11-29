// 工作概览 用户排行: the period's leaders on the headline's own figures,
// and the largest balances now.
export interface RankRow {
  userId: string;
  name?: string;
  phone?: string; // masked
  value: number;
  extra?: number;
  count?: number;
  refunded?: number;
}
export interface Rankings {
  spent: RankRow[]; // value: settled units (已使用积分); count: charged jobs
  paid: RankRow[]; // value: paid fen (实收金额); extra: points units; count: orders; refunded: fen
  jobs: RankRow[]; // value: generations (生成次数); extra: succeeded; count: works
  failed: RankRow[]; // value: failed generations; extra: generations
  active: RankRow[]; // value: active days
  balance: RankRow[]; // value: available + held units; extra: held
  totals: {
    spenders: number;
    spentUnits: number;
    payers: number;
    paidFen: number;
    creators: number;
    jobs: number;
    failed: number;
    activeUsers: number;
    activeDays: number;
  };
}
