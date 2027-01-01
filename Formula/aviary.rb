# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.368'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.368/aviary_v1.0.368_darwin_arm64.tar.gz'
      sha256 '71ac95026c85ff1f2aa23aa4222fdbf94e38e0d845ce9f5e669291f6f7faf658'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.368/aviary_v1.0.368_darwin_amd64.tar.gz'
      sha256 '9549c4fc47a5932396a7e910cf03ba73065ea8af378a631f205c68d64ac30c70'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.368/aviary_v1.0.368_linux_arm64.tar.gz'
      sha256 'c9a99fd26883304185cca28f60fa9115e069e6687faf2bf30c5ba0ac47619068'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.368/aviary_v1.0.368_linux_amd64.tar.gz'
      sha256 'd5dfcdacd6dd01a0ea3f36366b9656280bf7dd1b61f737ee87a3174cf650418a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
