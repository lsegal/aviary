# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.268'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.268/aviary_v1.0.268_darwin_arm64.tar.gz'
      sha256 'f409b50f8b9da4ebc758e1756fa7126b2217570ac751ae69ef7d3b54f028e23c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.268/aviary_v1.0.268_darwin_amd64.tar.gz'
      sha256 'c231dc8fdbde5a5731f75a4915e2c72434d9d5314b7bbb1772099af788a317b2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.268/aviary_v1.0.268_linux_arm64.tar.gz'
      sha256 '83ebf054a44a70cef91f51fe8afc8de509fbfb591a623000d9ffab9aba4769a9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.268/aviary_v1.0.268_linux_amd64.tar.gz'
      sha256 '0e3e2e3da16781baf5956774cc832ff04caab8ec5e98b93956aafe9f9502122a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
