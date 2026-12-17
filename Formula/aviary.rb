# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.203'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.203/aviary_v1.0.203_darwin_arm64.tar.gz'
      sha256 'bb42aaa669459841e4df4c0be8665bf85683451fe2637d239d456f543e767e03'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.203/aviary_v1.0.203_darwin_amd64.tar.gz'
      sha256 '68e0079e60af6275e376f9680f4695d5ed2f54d332ccd05aef4c056ef9014607'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.203/aviary_v1.0.203_linux_arm64.tar.gz'
      sha256 '8f69605054d7edb5a7214da98ae97c92e291fd506cdbd9e1dace3fc4de660960'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.203/aviary_v1.0.203_linux_amd64.tar.gz'
      sha256 '0da7e4122fd2a39ae85ebff741cd61d584af66a7af1be90510a262e946e19d8e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
