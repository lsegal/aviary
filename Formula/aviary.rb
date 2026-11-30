# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.48'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.48/aviary_v1.0.48_darwin_arm64.tar.gz'
      sha256 'c1ed9a16a6a1f5a9d0c1d80ddd31e7da42bf0715d8056b90eee1cf8fda7f5b8f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.48/aviary_v1.0.48_darwin_amd64.tar.gz'
      sha256 '937009f8f760b93230c001a6f1fdd29aeae8437c43e47e911aaa71047cff0722'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.48/aviary_v1.0.48_linux_arm64.tar.gz'
      sha256 'b6d6ad12bfa6a9753f86dd6c641f25fa5ecfe2759638c407b5360c1190b33235'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.48/aviary_v1.0.48_linux_amd64.tar.gz'
      sha256 '09e323bec4c073ad9752833792527f1fa2218a4b33396d19bec305dabd29513f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
