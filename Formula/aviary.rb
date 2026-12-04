# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.84'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.84/aviary_v1.0.84_darwin_arm64.tar.gz'
      sha256 '99ad85b57568608eb7fd82527bf06a144790a848fa1635efedc983277be3badf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.84/aviary_v1.0.84_darwin_amd64.tar.gz'
      sha256 'a744af636e45ee45d67a2f37d1b370b2bf7238fa2872433ebfc4c700e6e0e430'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.84/aviary_v1.0.84_linux_arm64.tar.gz'
      sha256 'a932c5e226ed5e90c353936989f2cc293dff651ec11dc4fd8968f3a06265fa8d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.84/aviary_v1.0.84_linux_amd64.tar.gz'
      sha256 'b52277e920073eb8979e1f9ef15aa5df00b8bec9b8989066ec8ff379f8a1332d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
