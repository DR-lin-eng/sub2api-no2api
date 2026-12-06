# Optional interface dependencies

构造函数从具体指针改为消费方接口时，`Normalize` 把带类型的 nil 转回 nil 接口，保留原来的可选依赖判断；已配置对象的指针和身份不变。
