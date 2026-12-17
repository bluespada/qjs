.PHONY: build build-debug clean

WASI_SDK_PATH ?= /opt/wasi-sdk
QJS_WASM_STACK_SIZE ?= 8388608
# wasi-sdk <=23 ships share/cmake/wasi-sdk.cmake (wasip1 by default).
# wasi-sdk >=24 splits it; p2/p3 target wasip2/wasip3, which wazero cannot load.
WASI_TOOLCHAIN := $(firstword $(wildcard \
	$(WASI_SDK_PATH)/share/cmake/wasi-sdk-p1.cmake \
	$(WASI_SDK_PATH)/share/cmake/wasi-sdk-toolchain.cmake \
	$(WASI_SDK_PATH)/share/cmake/wasi-sdk.cmake))
$(if $(WASI_TOOLCHAIN),,$(error no wasi-sdk toolchain file under $(WASI_SDK_PATH)/share/cmake))

build:
		@echo "Configuring and building qjs..."
		cd qjswasm/quickjs && \
		rm -rf build && \
		cmake -B build \
				-DQJS_BUILD_LIBC=ON \
				-DQJS_BUILD_CLI_WITH_MIMALLOC=OFF \
				-DQJS_WASM_STACK_SIZE=$(QJS_WASM_STACK_SIZE) \
				-DCMAKE_TOOLCHAIN_FILE=$(WASI_TOOLCHAIN) \
				-DCMAKE_PROJECT_INCLUDE=../qjswasm.cmake
		@echo "Building qjs target..."
		make -C qjswasm/quickjs/build qjswasm -j$(nproc)
		@echo "Copying build/qjswasm to top-level as qjs.wasm..."
		cp qjswasm/quickjs/build/qjswasm qjs.wasm

		wasm-opt -O3 --strip-debug qjs.wasm -o qjs.wasm

build-debug:
		@echo "Configuring and building qjs with runtime address debug..."
		cd qjswasm/quickjs && \
		rm -rf build && \
		cmake -B build \
				-DQJS_BUILD_LIBC=ON \
				-DQJS_BUILD_CLI_WITH_MIMALLOC=OFF \
				-DQJS_DEBUG_RUNTIME_ADDRESS=ON \
				-DQJS_WASM_STACK_SIZE=$(QJS_WASM_STACK_SIZE) \
				-DCMAKE_TOOLCHAIN_FILE=$(WASI_TOOLCHAIN) \
				-DCMAKE_PROJECT_INCLUDE=../qjswasm.cmake
		@echo "Building qjs target..."
		make -C qjswasm/quickjs/build qjswasm -j$(nproc)
		@echo "Copying build/qjswasm to top-level as qjs.wasm..."
		cp qjswasm/quickjs/build/qjswasm qjs.wasm

		wasm-opt -O3 qjs.wasm -o qjs.wasm

clean:
	@echo "Cleaning build directory..."
	cd quickjs && rm -rf build

test:
	./test.sh

lint:
	golangci-lint run
