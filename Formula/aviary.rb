# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.358'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.358/aviary_v1.0.358_darwin_arm64.tar.gz'
      sha256 '6fb6a2dfade34b5bd8fa3ea5a7e5176e589ff39bc2e7ef9153d77b2ed7b70102'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.358/aviary_v1.0.358_darwin_amd64.tar.gz'
      sha256 '6219ed904b33f09803d8723826a0b8cb53eccd39553aecc128b29d9ab1d524f7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.358/aviary_v1.0.358_linux_arm64.tar.gz'
      sha256 'efe44b1fc711252730f634fb1a1d9b316e37058cacb5062a4af2a689c3b2e3c9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.358/aviary_v1.0.358_linux_amd64.tar.gz'
      sha256 '2cc22be8665d4ca6c022588e61e954166eee924f1695bf82e694d2ad20bcced3'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
