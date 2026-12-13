# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.173'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.173/aviary_v1.0.173_darwin_arm64.tar.gz'
      sha256 'c16989161a69e3267f3ea197408592b59186f81110559d7623b6d2ff14977685'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.173/aviary_v1.0.173_darwin_amd64.tar.gz'
      sha256 '0985c373028355a354fa3821eb4ece7dcced0756d0651d326e7ed7c1c7629601'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.173/aviary_v1.0.173_linux_arm64.tar.gz'
      sha256 '7cc5ca0b47527569078044ede22fe584e6eeea8f6adc76a1d9e80b2c6d8796dc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.173/aviary_v1.0.173_linux_amd64.tar.gz'
      sha256 '0455f527f0e46370b6df374a91a28007868cb8e0689d7fb043415d7c7824c026'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
