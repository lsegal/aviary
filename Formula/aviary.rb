# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.232'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.232/aviary_v1.0.232_darwin_arm64.tar.gz'
      sha256 '29a827de64ccd990fab33cc3f502955261a396c43a736695259643a0d63d470b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.232/aviary_v1.0.232_darwin_amd64.tar.gz'
      sha256 '63de5f66a5dd6123c8302ea82b6dce1d08d87d8415f3b09b491f10c6b0e908a2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.232/aviary_v1.0.232_linux_arm64.tar.gz'
      sha256 '3c49cb7c7ec25e93d6357f6ec4c4fba72ce24e0445c4a8405c9edb7b0a591d7e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.232/aviary_v1.0.232_linux_amd64.tar.gz'
      sha256 '179e6ab535c597189388a2797496d4349f3bec355b5f66bfcc621b822a548416'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
