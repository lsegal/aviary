# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.205'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.205/aviary_v1.0.205_darwin_arm64.tar.gz'
      sha256 '888c9290ff44908c86eb99bfcce63e234e9e4d361efaf2791998157b1e278f9e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.205/aviary_v1.0.205_darwin_amd64.tar.gz'
      sha256 'b432a6fb874d8766a02749a2beec8b2a5443a70f14d3b6a51439cb2cc56f934d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.205/aviary_v1.0.205_linux_arm64.tar.gz'
      sha256 '5483b5f7b47ab25c0f56341c1f9e80d04074b479da8c1f22aee7f47a7efa9a77'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.205/aviary_v1.0.205_linux_amd64.tar.gz'
      sha256 '2f760838a394312e68caf5dd4a5c3f87c2538a8b0f8088d84a78fef2906c3fa6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
