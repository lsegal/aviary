# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.42'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.42/aviary_v1.0.42_darwin_arm64.tar.gz'
      sha256 'e5b48ee172322069e22d97b54b9e0c8e04e3358b6115cbd22fdd787971b44e6f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.42/aviary_v1.0.42_darwin_amd64.tar.gz'
      sha256 '58f72b98d063e147fa823a9a0766dd9e3b26d381e983ddc96807eddfba56b35e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.42/aviary_v1.0.42_linux_arm64.tar.gz'
      sha256 'd0a77fb67105b6327822d0113bfa6bd30ed995ea4e4f92424ffcbe8d56ba611b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.42/aviary_v1.0.42_linux_amd64.tar.gz'
      sha256 '5fd015827060df88d7b8cbd2a743208cf70bd1da0ebafdaacf4520b409bd5a7a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
