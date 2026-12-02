# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.59'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.59/aviary_v1.0.59_darwin_arm64.tar.gz'
      sha256 '2840384e92817b1ca5be8f9c22f3d66c9190b2f1c99becf068d203583f2e7a96'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.59/aviary_v1.0.59_darwin_amd64.tar.gz'
      sha256 '32b420a74d3dbff48c3cc5f816d3d134d7900c43752b7a1879b90ce3bc09cc33'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.59/aviary_v1.0.59_linux_arm64.tar.gz'
      sha256 '1159c494f74ea5eda8c471152826c4b3ce118c1cd0e2ed2af51093cbca3a0ae8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.59/aviary_v1.0.59_linux_amd64.tar.gz'
      sha256 'c3f1d2077a3c5228d240e75e028eaa2858676118f2dc70ed536ddda922f1389f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
